package lsp

// The parts of the Language Server Protocol 3.17 that Musica uses.

type position struct {
	Line      int `json:"line"`      // from 0
	Character int `json:"character"` // in UTF-16 units
}

type textRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type location struct {
	URI   string    `json:"uri"`
	Range textRange `json:"range"`
}

type textEdit struct {
	Range   textRange `json:"range"`
	NewText string    `json:"newText"`
}

type workspaceEdit struct {
	Changes map[string][]textEdit `json:"changes"`
}

type related struct {
	Location location `json:"location"`
	Message  string   `json:"message"`
}

type diagnostic struct {
	Range    textRange `json:"range"`
	Severity int       `json:"severity"`
	Code     string    `json:"code,omitempty"`
	Source   string    `json:"source"`
	Message  string    `json:"message"`
	Related  []related `json:"relatedInformation,omitempty"`
	Data     *fixData  `json:"data,omitempty"`
}

// fixData is what a quick fix needs. The editor sends it back.
type fixData struct {
	Help string `json:"help"`
	Fix  *fix   `json:"fix,omitempty"`
}

// fix is a change of the text. Its place is counted in bytes from the start of the mistake,
// because the editor moves the mistake while someone writes above it.
type fix struct {
	Title string `json:"title"`
	From  int    `json:"from"`
	Old   string `json:"old"` // what stands there. If it no longer does, the fix is too old
	New   string `json:"new"`
	Best  bool   `json:"best,omitempty"`
}

type document struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
	Text    string `json:"text"`
}

// params has every field of the requests that Musica answers.
type params struct {
	TextDocument document `json:"textDocument"`
	Position     position `json:"position"`
	NewName      string   `json:"newName"`
	Context      struct {
		IncludeDeclaration bool         `json:"includeDeclaration"`
		Diagnostics        []diagnostic `json:"diagnostics"`
	} `json:"context"`
	ContentChanges []struct {
		Range *textRange `json:"range"`
		Text  string     `json:"text"`
	} `json:"contentChanges"`
	ID any `json:"id"`
}

type codeLens struct {
	Range   textRange `json:"range"`
	Command command   `json:"command"`
}

type command struct {
	Title     string `json:"title"`
	Command   string `json:"command"`
	Arguments []any  `json:"arguments,omitempty"`
}

type completionItem struct {
	Label      string    `json:"label"`
	Kind       int       `json:"kind"`
	Detail     string    `json:"detail,omitempty"`
	Docs       string    `json:"documentation,omitempty"`
	SortText   string    `json:"sortText,omitempty"`
	FilterText string    `json:"filterText,omitempty"`
	TextEdit   *textEdit `json:"textEdit,omitempty"`
	// More are changes in other places, such as a line that uses a file.
	More []textEdit `json:"additionalTextEdits,omitempty"`
}

// Kinds of completions, which choose the icon.
const (
	kindFunction = 3
	kindVariable = 6
	kindClass    = 7
	kindModule   = 9
	kindKeyword  = 14
	kindFile     = 17
	kindValue    = 12
)

type markup struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type hover struct {
	Contents markup    `json:"contents"`
	Range    textRange `json:"range"`
}

type codeAction struct {
	Title       string         `json:"title"`
	Kind        string         `json:"kind"`
	Diagnostics []diagnostic   `json:"diagnostics,omitempty"`
	Preferred   bool           `json:"isPreferred,omitempty"`
	Edit        *workspaceEdit `json:"edit"`
}

type symbolInfo struct {
	Name     string       `json:"name"`
	Detail   string       `json:"detail,omitempty"`
	Kind     int          `json:"kind"`
	Range    textRange    `json:"range"`
	Selected textRange    `json:"selectionRange"`
	Children []symbolInfo `json:"children,omitempty"`
}
