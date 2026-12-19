package clitest2

type MaskDoc struct {
	OK              bool     `json:"ok"`
	Error           string   `json:"error"`
	File            string   `json:"file"`
	Mode            string   `json:"mode"`
	Bones           []string `json:"bones"`
	TrianglesBefore int      `json:"trianglesBefore"`
	TrianglesAfter  int      `json:"trianglesAfter"`
	VerticesAfter   int      `json:"verticesAfter"`
}
