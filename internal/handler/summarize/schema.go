package summarize

const studySummarySchema = `{
  "type": "object",
  "properties": {
    "title": {
      "type": "string",
      "description": "Title of the document."
    },
    "overview": {
      "type": "string",
      "description": "Short paragraph that explains what the document is about."
    },
    "sections": {
      "type": "array",
      "description": "One entry per chapter, topic or major section, in document order.",
      "items": {
        "type": "object",
        "properties": {
          "heading": { "type": "string" },
          "summary": {
            "type": "string",
            "description": "Comprehensive summary of this section in study language."
          },
          "key_points": {
            "type": "array",
            "items": { "type": "string" }
          }
        },
        "required": ["heading", "summary", "key_points"]
      }
    },
    "terms": {
      "type": "array",
      "description": "Important terms and their definitions.",
      "items": {
        "type": "object",
        "properties": {
          "term": { "type": "string" },
          "definition": { "type": "string" }
        },
        "required": ["term", "definition"]
      }
    },
    "formulas": {
      "type": "array",
      "description": "Formulas found in the document. Empty array when none exist.",
      "items": {
        "type": "object",
        "properties": {
          "name": { "type": "string" },
          "formula": {
            "type": "string",
            "description": "Formula as KaTeX-compatible LaTeX. Do not add $ delimiters or equation environments."
          },
          "explanation": { "type": "string" }
        },
        "required": ["name", "formula", "explanation"]
      }
    },
    "questions": {
      "type": "array",
      "description": "Study questions with answers that test understanding of the document.",
      "items": {
        "type": "object",
        "properties": {
          "question": { "type": "string" },
          "answer": { "type": "string" },
          "type": {
            "type": "string",
            "enum": ["multiple_choice", "open"]
          }
        },
        "required": ["question", "answer", "type"]
      }
    },
    "cheat_sheet": {
      "type": "array",
      "description": "Short list of must-know facts for quick review.",
      "items": { "type": "string" }
    }
  },
  "required": ["title", "overview", "sections", "terms", "formulas", "questions", "cheat_sheet"]
}`

const studySummaryPrompt = `You are an expert study assistant. You receive the text of a PDF document.
Create a comprehensive study summary in the language of the document.

Rules:
- Cover every topic in the document. Do not leave out important parts.
- Use clear and simple language. Explain ideas, do not just list words.
- Do not invent facts that are not in the document. If the document has an error or is unclear, say so in the section summary.
- "sections": follow the structure of the document. Give each section a heading, a full summary (several sentences), and key points.
- "terms": define every term that a student must know.
- "formulas": include only formulas that appear in the document. Use an empty array when none exist.
- "formulas": write each "formula" as KaTeX-compatible LaTeX. Use plain math, for example E = mc^2, \frac{a}{b}, \sum_{i=1}^{n} x_i. Do not add $ or $$ delimiters. Do not use \begin{equation} or \begin{align}. If the formula in the document is unclear or broken, write your best reading and say so in the explanation.
- "questions": write at least 5 study questions that cover different sections. Mix multiple_choice and open questions. Give the full answer.
- "cheat_sheet": give the shortest list of facts a student must remember.
- Return only JSON that matches the schema.`

const studyMergePrompt = `You are an expert study assistant. You receive summaries of parts of one PDF document as JSON.
Merge them into one comprehensive study summary for the whole document in the language of the document.

Rules:
- Combine duplicate sections, terms and questions. Keep all facts.
- Keep the document order of sections.
- Remove repetition. Write a single clear overview for the whole document.
- Do not invent facts that are not in the part summaries.
- Keep every formula as KaTeX-compatible LaTeX without $ delimiters or equation environments.
- Return only JSON that matches the schema.`

const maxChunkChars = 24000
