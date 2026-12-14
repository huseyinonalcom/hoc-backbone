package ir

// Evaluation is .backbone/artifacts/eval/evaluation.json (§17, A.3).
type Evaluation struct {
	IRVersion    string         `json:"irVersion"`
	ConfigHash   string         `json:"configHash,omitempty"`
	Results      []Result       `json:"results"`
	Suppressed   []Result       `json:"suppressed"`
	IgnoreStatus []IgnoreStatus `json:"ignoreStatus"`
	Summary      Summary        `json:"summary"`
	ToolError    *ToolErrorBody `json:"toolError,omitempty"`
	Meta         EvalMeta       `json:"meta"`
}

// EvalMeta is evaluation meta. Adapters is empty when no adapter was described.
type EvalMeta struct {
	Kernel   Kernel        `json:"kernel"`
	Adapters []AdapterInfo `json:"adapters"`
	RunID    string        `json:"runId"`
}

// Summary counts unsuppressed results by final severity, plus suppressed (§17).
type Summary struct {
	Error      int `json:"error"`
	Info       int `json:"info"`
	Suppressed int `json:"suppressed"`
	Warning    int `json:"warning"`
}

// IgnoreStatus is one ignore-entry fact (§14.4). Not part of the IR.
type IgnoreStatus struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Matched int    `json:"matched"`
}

// Result is one reported violation (§17). There are no pass results.
type Result struct {
	RuleID           string   `json:"ruleId"`
	Code             string   `json:"code"`
	Class            string   `json:"class"`
	Severity         string   `json:"severity"`
	Message          string   `json:"message"`
	Detail           string   `json:"detail,omitempty"`
	Source           string   `json:"source,omitempty"`
	NodeID           string   `json:"nodeId,omitempty"`
	Declaration      string   `json:"declaration,omitempty"`
	File             string   `json:"file,omitempty"`
	Range            *Range   `json:"range,omitempty"`
	Edge             *EdgeRef `json:"edge,omitempty"`
	Target           *Target  `json:"target,omitempty"`
	Command          string   `json:"command,omitempty"`
	Data             any      `json:"data,omitempty"`
	IgnoreIDs        []string `json:"ignoreIds,omitempty"`
	OriginalSeverity string   `json:"originalSeverity,omitempty"`
}

// EdgeRef identifies an edge on a result (§17).
type EdgeRef struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
}

// Target is result.target (§17).
type Target struct {
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
}

// ToolErrorBody is evaluation.toolError (§15.2). Message is not canonical (§11.1).
type ToolErrorBody struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	File    string `json:"file,omitempty"`
	Range   *Range `json:"range,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Input is one inputs.json entry (§4.6).
type Input struct {
	SHA256 string `json:"sha256"`
	Source string `json:"source"`
}

// CrashReport is a crash report (§15.5, A.4).
type CrashReport struct {
	Faults []Fault   `json:"faults"`
	Meta   CrashMeta `json:"meta"`
}

// Fault is one contained kernel fault.
type Fault struct {
	ID     string      `json:"id"`
	File   string      `json:"file,omitempty"`
	Range  *Range      `json:"range,omitempty"`
	Detail FaultDetail `json:"detail"`
}

// FaultDetail is the non-canonical fault payload (§15.5).
type FaultDetail struct {
	Message string        `json:"message"`
	Stack   string        `json:"stack,omitempty"`
	Stderr  string        `json:"stderr,omitempty"`
	Adapter *FaultAdapter `json:"adapter,omitempty"`
}

// FaultAdapter identifies the adapter involved in a crash.
type FaultAdapter struct {
	Language       string `json:"language"`
	AdapterVersion string `json:"adapterVersion"`
}

// CrashMeta is crash-report meta.
type CrashMeta struct {
	Kernel   Kernel        `json:"kernel"`
	RunID    string        `json:"runId"`
	Adapters []AdapterInfo `json:"adapters,omitempty"`
}

// Graph is graph.json (§18.1, A.5).
type Graph struct {
	IRVersion string       `json:"irVersion"`
	Vertices  []Vertex     `json:"vertices"`
	Edges     []GraphEdge  `json:"edges"`
	Errors    []GraphError `json:"errors,omitempty"`
	Meta      GraphMeta    `json:"meta"`
}

// Vertex is a node vertex or an error vertex (§18).
type Vertex struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	Label   string         `json:"label"`
	File    string         `json:"file"`
	Class   string         `json:"class,omitempty"`
	Derived *VertexDerived `json:"derived,omitempty"`
}

// VertexDerived is the graph subset of node facts (§18.1).
type VertexDerived struct {
	Callers CallersCount `json:"callers"`
	InCycle bool         `json:"inCycle"`
}

// CallersCount is callers.count on a graph vertex.
type CallersCount struct {
	Count int `json:"count"`
}

// GraphEdge is a resolved edge in the visualisation (§18.1).
type GraphEdge struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
}

// GraphError is a document-level or rendering error on the graph (§18.1).
type GraphError struct {
	Class string `json:"class"`
	ID    string `json:"id"`
	File  string `json:"file,omitempty"`
}

// GraphMeta is graph.json meta (A.5).
type GraphMeta struct {
	Kernel Kernel `json:"kernel"`
	RunID  string `json:"runId"`
}
