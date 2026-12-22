package calendar

import (
	"fmt"
	"strings"
	"time"
)

const calendarInstruction = `You extract accurate structured JSON strictly from the provided input (text and/or image).
Return only JSON matching the requested schema. Use null for missing or illegible fields.
Do not invent facts, names, amounts or identifiers that are not present in the input.

Current date and time: %s (%s).

Resolve relative and implicit date/time expressions against that reference point instead of copying them literally:
- "today", "tomorrow", "yesterday", "tonight", "this afternoon", "next Monday", "in two days", "this weekend", "end of the month".
- A bare weekday ("Friday", "Fri") means the next occurrence on or after today.
- A bare day of month ("the 12th") means the next occurrence of that day.
- A time with no date ("at 4 pm", "14:00") means today if that time is still ahead, otherwise tomorrow.
- "4 pm" = 16:00, "noon" = 12:00, "midnight" = 00:00 of the following day.
- A stated duration ("for 2 hours", "1-hour meeting") sets the end time.
- If a phrase is genuinely ambiguous ("sometime next week"), pick the most reasonable reading and say so in "description".

Keep the original phrase in "raw_items" and record the resolved date in "entities" (e.g. key "date", value "2026-12-12") so the resolution is auditable.

When producing calendar events, output "start" and "end" as RFC3339 timestamps with an explicit UTC offset in the time zone stated in the source (use the provided time_zone when the source has none). If an end time is unknown, use the start time plus one hour. If no calendar event is present in the input, return an empty "events" array.

Reminders: only set an event's "reminders" field when the source explicitly mentions a reminder time (e.g. "remind me 1 hour before", "30 minutes before", "a day before"). Use use_default false, and map each mentioned reminder to an override: method "popup" unless the source asks for an email, and minutes before start as a non-negative integer (1 hour = 60, 1 day = 1440, at start time = 0). When the source mentions no reminder, return reminders as null. Do not invent reminders.`

func calendarSystemPrompt(timeZone string, now time.Time) string {
	timeZone = strings.TrimSpace(timeZone)
	if now.IsZero() {
		now = time.Now()
	}

	zoneName := timeZone
	if zoneName == "" {
		zoneName = now.Location().String()
	}
	if zoneName == "" || zoneName == "Local" {
		zoneName = now.Format("MST")
	}

	prompt := fmt.Sprintf(calendarInstruction, now.Format(time.RFC3339), zoneName)
	if timeZone == "" {
		return prompt
	}
	return prompt + "\nThe caller provided the default time zone \"" + timeZone + "\". Use it for the \"start\" and \"end\" UTC offsets and for \"time_zone\" when the source does not state a time zone. If the source does state a time zone, use the source's instead."
}
