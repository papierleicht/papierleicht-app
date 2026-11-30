package model

// LineAttribute is a property of the item of an invoice line, such as a
// serial number, a batch or a colour: BG-32 with its name (BT-160) and
// value (BT-161). Both are required (BR-54).
type LineAttribute struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AttributeIncomplete explains BR-54 to the user.
const AttributeIncomplete = "Gib bei jedem Merkmal einen Namen und einen Wert an, zum Beispiel „Seriennummer“ und „SN-1234“."
