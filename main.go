package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gocolly/colly/v2"
)

// Definition represents the structure for a single sense of a word.
type Definition struct {
	Sense      string   `json:"sense"`
	Definition string   `json:"definition"`
	Examples   []string `json:"examples"`
}

// WordEntry represents the complete dictionary entry for a word.
type WordEntry struct {
	Word          string       `json:"word"`
	PartOfSpeech  string       `json:"part_of_speech"`
	BritishAudio  string       `json:"british_audio"`
	AmericanAudio string       `json:"american_audio"`
	PhoneticBr    string       `json:"phonetic_br"`
	PhoneticUs    string       `json:"phonetic_us"`
	Definitions   []Definition `json:"definitions"`
}

// ErrorResponse struct for consistent JSON error messages.
type ErrorResponse struct {
	Message string `json:"message"`
	Code    int    `json:"code"` // Optionally include HTTP status code
}

var (
	dictionaryData []WordEntry
	dictMutex      sync.RWMutex // Mutex for protecting dictionaryData
	collyCollector *colly.Collector
	outputFileName = "dictionary.json" // Persistent storage file
)

func withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Allow all origins (you can restrict this to specific domains if needed)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		// Allow specific headers
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		// Allow specific methods
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")

		// Handle preflight request
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Call the actual handler
		next(w, r)
	}
}

func main() {
	// Initialize Colly collector once
	collyCollector = colly.NewCollector()
	collyCollector.UserAgent = "Mozilla/5.0 (compatible; your-bot/1.0)"

	// Load existing dictionary data on startup
	err := loadDictionaryData()
	if err != nil {
		log.Printf("Warning: Could not load existing dictionary data. Starting with an empty dictionary: %v", err)
		dictionaryData = []WordEntry{} // Initialize as empty slice if file doesn't exist or is invalid
	} else {
		log.Printf("Loaded %d words from %s", len(dictionaryData), outputFileName)
	}

	http.HandleFunc("/search", withCORS(searchWordHandler))

	port := ":8080"
	fmt.Printf("Server listening on port %s...\n", port)
	log.Fatal(http.ListenAndServe(port, nil))
}

// searchWordHandler handles API requests to search for a word.
func searchWordHandler(w http.ResponseWriter, r *http.Request) {
	word := r.URL.Query().Get("word")
	if word == "" {
		respondWithError(w, http.StatusBadRequest, "Word parameter is required")
		return
	}

	// 1. Check if word exists in in-memory dictionaryData
	dictMutex.RLock() // Use RLock for read access
	for _, entry := range dictionaryData {
		if strings.EqualFold(entry.Word, word) {
			dictMutex.RUnlock()
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(entry)
			log.Printf("Word '%s' found in cache.", word)
			return
		}
	}
	dictMutex.RUnlock()

	// 2. If not found, scrape using Colly
	log.Printf("Word '%s' not found in cache. Attempting to scrape...", word)
	scrapedWord, err := scrapeWord(word)
	if err != nil {
		log.Printf("Error scraping word '%s': %v", word, err)
		if strings.Contains(err.Error(), "word not found") { // Check for our specific "word not found" error
			respondWithError(w, http.StatusNotFound, fmt.Sprintf("The word '%s' does not exist in the dictionary.", word))
		} else {
			respondWithError(w, http.StatusInternalServerError, fmt.Sprintf("%v is not exist", word))
		}
		return
	}

	// 3. Add to in-memory dictionaryData and save to file
	dictMutex.Lock() // Use Lock for write access
	dictionaryData = append(dictionaryData, scrapedWord)
	err = writeWordEntriesToFile(outputFileName, dictionaryData)
	if err != nil {
		log.Printf("Error saving dictionary data to file after scraping '%s': %v", word, err)
		// Do not return an error to the client here, as the word was successfully scraped and is in memory.
		// This is just a persistence issue.
	}
	dictMutex.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(scrapedWord)
	log.Printf("Word '%s' scraped and saved successfully.", word)
}

// scrapeWord uses Colly to fetch word details from Oxford Learner's Dictionaries.
func scrapeWord(word string) (WordEntry, error) {
	var entry WordEntry
	var scrapeErr error
	var foundDefinition bool // Flag to indicate if a definition was found
	var wg sync.WaitGroup    // Use a WaitGroup to ensure the OnHTML callback completes

	wg.Add(1)

	// Clone the collector for each scrape operation to avoid issues with state
	c := collyCollector.Clone()

	c.OnHTML("div.entry", func(e *colly.HTMLElement) {
		defer wg.Done() // Signal that this goroutine is done when the callback finishes
		entry.Word = strings.TrimSpace(e.ChildText("h1.headword"))
		entry.PartOfSpeech = strings.TrimSpace(e.ChildText("span.pos"))
		entry.BritishAudio = e.ChildAttr(".phons_br .sound", "data-src-mp3")
		entry.AmericanAudio = e.ChildAttr(".phons_n_am .sound", "data-src-mp3")
		entry.PhoneticBr = strings.TrimSpace(e.ChildText(".phons_br span.phon"))
		entry.PhoneticUs = strings.TrimSpace(e.ChildText(".phons_n_am span.phon"))

		e.ForEach("ol.senses_multiple > li.sense", func(_ int, el *colly.HTMLElement) {
			def := Definition{
				Sense:      el.Attr("sensenum"),
				Definition: strings.TrimSpace(el.ChildText("span.def")),
			}
			el.ForEach("ul.examples li", func(_ int, ex *colly.HTMLElement) {
				def.Examples = append(def.Examples, strings.TrimSpace(ex.Text))
			})
			entry.Definitions = append(entry.Definitions, def)
		})

		// After processing the HTML, check if we found a valid word entry
		if entry.Word != "" && len(entry.Definitions) > 0 {
			foundDefinition = true
		}
	})

	c.OnError(func(r *colly.Response, err error) {
		defer wg.Done()                          // Signal that this goroutine is done on error too
		if r.StatusCode == http.StatusNotFound { // Check for 404 specifically
			scrapeErr = fmt.Errorf("word not found: The dictionary page for '%s' returned a 404 Not Found.", word)
		} else {
			scrapeErr = fmt.Errorf("error crawling %s: %v (Status: %d)", r.Request.URL.String(), err, r.StatusCode)
		}
	})

	wordURL := fmt.Sprintf("https://www.oxfordlearnersdictionaries.com/definition/english/%s", word)
	err := c.Visit(wordURL)
	if err != nil {
		return WordEntry{}, fmt.Errorf("failed to initiate visit to URL %s: %w", wordURL, err)
	}

	wg.Wait() // Wait for the OnHTML or OnError callback to complete

	if scrapeErr != nil {
		return WordEntry{}, scrapeErr
	}

	// If OnHTML ran but didn't populate a valid entry, it means the word wasn't found on the page
	if !foundDefinition {
		return WordEntry{}, fmt.Errorf("word not found: Could not extract definition for '%s' from the page. It might not exist.", word)
	}

	return entry, nil
}

// loadDictionaryData loads a slice of WordEntry structs from a JSON file.
func loadDictionaryData() error {
	file, err := os.Open(outputFileName)
	if err != nil {
		// If file doesn't exist, it's not an error to start with an empty dictionary
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to open file %s: %w", outputFileName, err)
	}
	defer file.Close()

	bytes, err := ioutil.ReadAll(file)
	if err != nil {
		return fmt.Errorf("failed to read file %s: %w", outputFileName, err)
	}

	// If the file is empty, Unmarshal will return io.EOF which is an error.
	// We should handle this as an empty dictionary.
	if len(bytes) == 0 {
		dictMutex.Lock()
		dictionaryData = []WordEntry{}
		dictMutex.Unlock()
		return nil
	}

	dictMutex.Lock() // Acquire write lock before modifying shared data
	defer dictMutex.Unlock()
	if err := json.Unmarshal(bytes, &dictionaryData); err != nil {
		return fmt.Errorf("failed to unmarshal JSON from file %s: %w", outputFileName, err)
	}

	return nil
}

// writeWordEntriesToFile writes a slice of WordEntry structs to a JSON file.
func writeWordEntriesToFile(filename string, entries []WordEntry) error {
	jsonData, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal word entries to JSON: %w", err)
	}

	err = ioutil.WriteFile(filename, jsonData, 0644)
	if err != nil {
		return fmt.Errorf("failed to write JSON data to file %s: %w", filename, err)
	}

	return nil
}

// respondWithError sends a JSON error response to the client.
func respondWithError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(ErrorResponse{Message: message, Code: code})
}
