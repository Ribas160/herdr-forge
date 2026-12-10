package images

const (
	DefaultCellWidth  = 10
	DefaultCellHeight = 20
)

// Box is the cells an image of width×height pixels takes in at most maxCols×maxRows cells of cellW×cellH
// pixels: its aspect ratio kept, never enlarged past its natural size, at least one cell.
func Box(width, height, maxCols, maxRows, cellW, cellH int) (cols, rows int) {
	if width <= 0 || height <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0
	}

	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = DefaultCellWidth, DefaultCellHeight
	}

	scale := min(1, float64(maxCols*cellW)/float64(width), float64(maxRows*cellH)/float64(height))
	cols = int(float64(width)*scale/float64(cellW) + 0.5)
	rows = int(float64(height)*scale/float64(cellH) + 0.5)

	return min(max(cols, 1), maxCols), min(max(rows, 1), maxRows)
}
