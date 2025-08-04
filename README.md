# 📘 go-english

**go-english** is a lightweight English dictionary API built in Go that scrapes word definitions, phonetics, audio pronunciations, and example usages from Oxford Learner’s Dictionaries using [Colly](https://github.com/gocolly/colly). It caches results in memory and stores them persistently in a JSON file for faster repeated lookups.

---

## ✨ Features

- ✅ Search for English words and get:
  - Word and part of speech
  - British and American phonetics
  - British and American audio pronunciation URLs
  - Multiple senses and example usages
- 🔁 Automatic caching and persistence to `dictionary.json`
- 🔍 Scrapes Oxford Learner’s Dictionary if word is not in local cache
- ⚡ Fast in-memory search
- 🔒 Thread-safe with mutex-protected access
- 🌐 CORS support for browser usage

---

## 📦 Prerequisites

- Go 1.18 or later installed
- Internet connection (for scraping Oxford dictionary)

---

## 🚀 Getting Started

### 1. Clone the repository

```bash
git clone https://github.com/ntdat104/go-english.git
cd go-english
go mod tidy
```

### 2. Run the Server
```bash
go run main.go
```

```bash
GET /search?word=<your_word>
```

```bash
curl "http://localhost:8080/search?word=happy"
```

```bash
{
  "word": "happy",
  "part_of_speech": "adjective",
  "british_audio": "https://www.oxfordlearnersdictionaries.com/media/english/uk_pron/h/hap/happy/happy__gb_1.mp3",
  "american_audio": "https://www.oxfordlearnersdictionaries.com/media/english/us_pron/h/hap/happy/happy__us_1.mp3",
  "phonetic_br": "/ˈhæpi/",
  "phonetic_us": "/ˈhæpi/",
  "definitions": [
    {
      "sense": "1",
      "definition": "feeling or showing pleasure",
      "examples": [
        "She looks very happy.",
        "We are happy to announce the winner."
      ]
    }
  ]
}
```