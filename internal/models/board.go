package models

type Board struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"-"`
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type Column struct {
	ID        int64   `json:"id"`
	BoardID   int64   `json:"board_id"`
	Name      string  `json:"name"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type Card struct {
	ID          int64   `json:"id"`
	ColumnID    int64   `json:"column_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DueDate     *string `json:"due_date"`
	Position    float64 `json:"position"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type Label struct {
	ID        int64  `json:"id"`
	BoardID   int64  `json:"board_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	CreatedAt string `json:"created_at"`
}

type ChecklistItem struct {
	ID        int64   `json:"id"`
	CardID    int64   `json:"card_id"`
	Text      string  `json:"text"`
	Done      int     `json:"done"`
	Position  float64 `json:"position"`
	CreatedAt string  `json:"created_at"`
}
