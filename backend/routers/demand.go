package routers

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"hackathon/backend/demand"
)

const maxSalesWorkbookSize = 25 << 20 // 25 MiB

// BaselineRequest contains the inputs for the current baseline stage.
// Future known factors can be added here without changing the route contract.
type BaselineRequest struct {
	TargetDate time.Time
	Sales      []demand.Sale
}

// BaselineItem is the current compact output; later pipeline stages can enrich it.
type BaselineItem struct {
	Position string  `json:"position"`
	Quantity float64 `json:"quantity"`
	Reason   string  `json:"reason"`
}

func RegisterDemandRoutes(r *gin.Engine) {
	r.POST("/api/demand/baseline", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSalesWorkbookSize)
		dateText := strings.TrimSpace(c.PostForm("target_date"))
		if dateText == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target_date is required (YYYY-MM-DD)"})
			return
		}
		targetDate, err := time.Parse("2006-01-02", dateText)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target_date must use YYYY-MM-DD format"})
			return
		}
		header, err := c.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
			return
		}
		if !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "file must be an .xlsx workbook"})
			return
		}
		if header.Size > maxSalesWorkbookSize {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "workbook exceeds 25 MiB"})
			return
		}
		file, err := header.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "could not read workbook"})
			return
		}
		defer file.Close()
		readerAt, ok := file.(interface {
			ReadAt([]byte, int64) (int, error)
		})
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "uploaded workbook cannot be read"})
			return
		}
		sales, err := demand.ReadSecondSheetFromReader(readerAt, header.Size)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid sales workbook: " + safeWorkbookError(err)})
			return
		}

		request := BaselineRequest{TargetDate: targetDate, Sales: sales}
		baselines := demand.CalculateBaseline(request.Sales, request.TargetDate, 0)
		items := make([]BaselineItem, 0, len(baselines))
		for _, baseline := range baselines {
			items = append(items, BaselineItem{Position: baseline.SKU, Quantity: baseline.Quantity, Reason: ""})
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	})
}

func safeWorkbookError(err error) string {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return "request exceeds 25 MiB"
	}
	return err.Error()
}
