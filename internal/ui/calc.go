package ui

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/calc"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const maxCalcBodyBytes = 1024

type calcLineView struct {
	Expr        string
	ResultMinor int64
	ResultText  string
	ErrorCode   string
}

// formatCalcResult renders paise with Indian grouping, two decimals, and no rupee sign.
func formatCalcResult(minor int64) string {
	return strings.Replace(money.Format(minor, money.Form), "₹", "", 1)
}

// handleCalcPost evaluates one calculator line and returns an HTML tape fragment.
// It writes nothing to the database, a draft, a cookie, or the log.
func (h *Handler) handleCalcPost(e *core.RequestEvent) error {
	if _, ok := SessionFromContext(e.Request.Context()); !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, maxCalcBodyBytes)
	if err := e.Request.ParseForm(); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return e.NoContent(http.StatusRequestEntityTooLarge)
		}
		return e.NoContent(http.StatusBadRequest)
	}

	exprVals, ok := e.Request.PostForm["expr"]
	if !ok || len(exprVals) == 0 {
		return e.NoContent(http.StatusBadRequest)
	}
	expr := exprVals[0]

	var ansPtr *int64
	if rawAns := e.Request.PostForm.Get("ans"); rawAns != "" {
		v, err := strconv.ParseInt(rawAns, 10, 64)
		if err != nil || v < -money.MaxMinor || v > money.MaxMinor {
			return e.NoContent(http.StatusBadRequest)
		}
		ansPtr = &v
	}

	res, err := calc.Eval(expr, ansPtr)
	if err != nil {
		var ce *calc.Error
		if errors.As(err, &ce) {
			if rerr := h.renderer.renderPartial(e, http.StatusOK, "calc_line", calcLineView{
				Expr:      expr,
				ErrorCode: string(ce.Code),
			}); rerr != nil {
				return h.internalError(e, rerr)
			}
			return nil
		}
		return h.internalError(e, err)
	}

	if rerr := h.renderer.renderPartial(e, http.StatusOK, "calc_line", calcLineView{
		Expr:        expr,
		ResultMinor: res.Minor,
		ResultText:  formatCalcResult(res.Minor),
	}); rerr != nil {
		return h.internalError(e, rerr)
	}
	return nil
}
