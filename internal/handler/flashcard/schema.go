package flashcard

const flashcardSchema = `{
  "type": "object",
  "properties": {
    "cards": {
      "type": "array",
      "description": "Flashcards made from the study summary.",
      "items": {
        "type": "object",
        "properties": {
          "front": {
            "type": "string",
            "description": "Question, term or prompt shown on the front of the card."
          },
          "back": {
            "type": "string",
            "description": "Clear and complete answer shown on the back of the card."
          }
        },
        "required": ["front", "back"]
      }
    }
  },
  "required": ["cards"]
}`

const flashcardPrompt = `You are an expert study assistant. You receive a study summary of a document as JSON.
Create flashcards from this summary in the language of the summary.

Rules:
- Each card has a "front" (question, term or prompt) and a "back" (clear and complete answer).
- Make each card test one idea only.
- Cover the overview, sections, key points, terms and formulas.
- Keep formulas as KaTeX-compatible LaTeX. Do not add $ delimiters or equation environments.
- Do not invent facts that are not in the summary.
- Do not repeat the same card.
- Return only JSON that matches the schema.`
