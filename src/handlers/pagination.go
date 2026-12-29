package handlers

import (
	"net/http"
	"strconv"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

// ListPage describes the position in a list that only has links to the previous and next page.
type ListPage struct {
	TotalCount int
	Page       int
	PageSize   int
	TotalPages int
}

func newListPage(page, pageSize, totalCount int) ListPage {
	return ListPage{
		TotalCount: totalCount,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: max((totalCount+pageSize-1)/pageSize, 1),
	}
}

func pageFromQuery(r *http.Request) int {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

type PaginationData struct {
	CurrentPage int
	TotalPages  int
	PageSize    int
	PageNumbers []int
	TotalCount  int
	RangeStart  int // First item number (1-indexed)
	RangeEnd    int // Last item number
}

func CalculatePagination(totalCount, currentPage, pageSize int) PaginationData {
	if pageSize <= 0 {
		pageSize = accounts.DefaultPageSize
	}

	totalPages := (totalCount + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}

	if currentPage < 1 {
		currentPage = 1
	}
	if currentPage > totalPages {
		currentPage = totalPages
	}

	pageNumbers := calculatePageNumbers(currentPage, totalPages)

	rangeStart := (currentPage-1)*pageSize + 1
	rangeEnd := currentPage * pageSize
	if rangeEnd > totalCount {
		rangeEnd = totalCount
	}
	if totalCount == 0 {
		rangeStart = 0
		rangeEnd = 0
	}

	return PaginationData{
		CurrentPage: currentPage,
		TotalPages:  totalPages,
		PageSize:    pageSize,
		PageNumbers: pageNumbers,
		TotalCount:  totalCount,
		RangeStart:  rangeStart,
		RangeEnd:    rangeEnd,
	}
}

func calculatePageNumbers(currentPage, totalPages int) []int {
	if totalPages <= 5 {
		pages := make([]int, totalPages)
		for i := 0; i < totalPages; i++ {
			pages[i] = i + 1
		}
		return pages
	}

	start := currentPage - 2
	end := currentPage + 2

	if start < 1 {
		end += (1 - start)
		start = 1
	}
	if end > totalPages {
		start -= (end - totalPages)
		end = totalPages
	}
	if start < 1 {
		start = 1
	}

	pages := make([]int, 0, end-start+1)
	for i := start; i <= end; i++ {
		pages = append(pages, i)
	}
	return pages
}
