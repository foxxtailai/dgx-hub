package validation

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"dgx-hub/internal/model"
)

var serviceActionID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var iconColor = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

// validIcon checks document shape only. The stored SVG is untrusted markup.
// Render it only as an image or CSS mask, never inline or in an embedded document.
func validIcon(svg string) bool {
	if svg == "" {
		return true
	}
	if len(svg) > 32768 {
		return false
	}
	decoder := xml.NewDecoder(strings.NewReader(svg))
	depth, roots := 0, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return roots == 1 && depth == 0
		}
		if err != nil {
			return false
		}
		switch element := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots > 1 || element.Name.Local != "svg" || element.Name.Space != "http://www.w3.org/2000/svg" {
					return false
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(element)) != "" {
				return false
			}
		}
	}
}

func buttonSettings(b model.ActionButton) error {
	if !validIcon(b.SVG) {
		return errors.New("enter a valid SVG image with its SVG namespace (maximum 32 KiB)")
	}
	if b.Color != "" && !iconColor.MatchString(b.Color) {
		return errors.New("icon color must be a six-digit hex color")
	}
	return nil
}

func serviceSettings(v *model.ServiceSettings) error {
	if !validIcon(v.Icon) {
		return errors.New("invalid service SVG icon (maximum 32 KiB)")
	}
	if err := buttonSettings(v.Open); err != nil {
		return err
	}
	if strings.TrimSpace(v.CheckCommand) == "" {
		v.CheckCommand = ""
	}
	if len(v.CheckCommand) > 16384 || strings.ContainsRune(v.CheckCommand, 0) {
		return errors.New("invalid activity command")
	}
	if v.IntervalSeconds == 0 && v.CheckCommand == "" {
		v.IntervalSeconds = 30
	}
	if v.IntervalSeconds < 1 || v.IntervalSeconds > 86400 {
		return errors.New("polling interval must be between 1 and 86400 seconds")
	}
	if len(v.Actions) > 50 {
		return errors.New("a service can have at most 50 actions")
	}
	seen := map[string]bool{"open": true}
	for i := range v.Actions {
		action := &v.Actions[i]
		if !serviceActionID.MatchString(action.ID) || seen[action.ID] {
			return errors.New("each service action needs a unique ID")
		}
		seen[action.ID] = true
		if err := buttonSettings(action.ActionButton); err != nil {
			return fmt.Errorf("action %d: %w", i+1, err)
		}
		definition := model.Action{Name: action.Name, Steps: action.Steps}
		if err := Action(&definition); err != nil {
			return fmt.Errorf("action %d: %w", i+1, err)
		}
		action.Name = definition.Name
	}
	return nil
}
