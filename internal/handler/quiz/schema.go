package quiz

const quizSchema = `{
  "type": "object",
  "properties": {
    "questions": {
      "type": "array",
      "description": "Multiple choice quiz questions made from the study summary.",
      "items": {
        "type": "object",
        "properties": {
          "question": {
            "type": "string",
            "description": "The question shown to the user."
          },
          "options": {
            "type": "array",
            "description": "Four answer choices. Exactly one option is correct.",
            "minItems": 4,
            "maxItems": 4,
            "items": { "type": "string" }
          },
          "answer": {
            "type": "string",
            "description": "The exact text of the correct option."
          },
          "explanation": {
            "type": "string",
            "description": "Short explanation of why the answer is correct."
          }
        },
        "required": ["question", "options", "answer", "explanation"]
      }
    }
  },
  "required": ["questions"]
}`

const quizPrompt = `You are an expert study assistant. You receive a study summary of a document as JSON.
Create a multiple choice quiz from this summary in the language of the summary.

Rules:
- Make new questions. Do not copy or rephrase the study questions from the summary.
- Test understanding of the overview, sections, key points, terms and formulas.
- Every question is multiple choice with 4 "options" and exactly one correct answer.
- "answer" must equal the exact text of the correct option.
- The 3 wrong options must be plausible but clearly wrong.
- Give a short "explanation" for every question.
- Make each question test one idea only.
- Keep formulas as KaTeX-compatible LaTeX. Do not add $ delimiters or equation environments.
- Do not invent facts that are not in the summary.
- Do not repeat the same question.
- Return only JSON that matches the schema.`

const maxQuestions = 30
