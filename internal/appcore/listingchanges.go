package appcore

// The ad change history delivery: the recorded ListingHistory snapshots
// of one ad paired into consecutive observations and reduced to the
// fields the user asked to see separated — price, title, description.
// One ChangeGroup is one observation moment that changed something (it
// can carry one or several field rows); the frontend renders it in the
// change-history popup of the detail page, next to the provenance line
// ("Anunț kZiyu · din cache, preluat la …").
//
// The data is local (the ListingHistory document): no network, no
// credential material, nothing invented — a field that OLX does not
// publish simply does not appear.

import (
	"strconv"
	"time"
)

// ChangeField enumerates the tracked fields of a change row.
type ChangeField string

const (
	FieldPrice       ChangeField = "price"
	FieldTitle       ChangeField = "title"
	FieldDescription ChangeField = "description"
)

// FieldChange is one field's transition between two consecutive
// observations. OldValue/NewValue carry the public display strings;
// for the price the numeric values travel too, so the frontend can
// point its rise/fall arrow in the honest direction.
type FieldChange struct {
	Field ChangeField `json:"field"`

	OldValue string `json:"oldValue"`
	NewValue string `json:"newValue"`

	// OldPrice/NewPrice are the numeric prices (major unit) behind the
	// display strings of a FieldPrice row; zero when a side has none.
	OldPrice float64 `json:"oldPrice,omitempty"`
	NewPrice float64 `json:"newPrice,omitempty"`
}

// ChangeGroup is one observation moment and the fields that changed
// against the previous observation. The moment is when the app saw the
// new state, not when OLX applied it (the public page does not say).
type ChangeGroup struct {
	At time.Time `json:"at"`

	Changes []FieldChange `json:"changes"`
}

// ListingChangesDelivery is one finished change-history read. Groups is
// nil when nothing was recorded yet — an honest empty state, never an
// invented baseline.
type ListingChangesDelivery struct {
	Groups []ChangeGroup `json:"groups,omitempty"`
}

// ChangeHistory returns the recorded change history of one ad, oldest
// observation first. id accepts either identifier form: the history
// store is keyed by the short code, so a numeric-only id is resolved
// through the local favorites' summaries (same rule as PriceHistory).
func (s *AccountService) ChangeHistory(id string) ListingChangesDelivery {
	n, _ := strconv.ParseInt(id, 10, 64)
	snaps := s.history.Snapshots(id, n)
	if len(snaps) == 0 {
		for _, e := range s.locals.List() {
			if (id != "" && e.Listing.ID == id) || (n > 0 && e.Listing.NumericID == n) {
				if snaps = s.history.Snapshots(e.Listing.ID, 0); len(snaps) > 0 {
					break
				}
			}
		}
	}

	groups := make([]ChangeGroup, 0, len(snaps))
	for i := 1; i < len(snaps); i++ {
		prev, cur := snaps[i-1], snaps[i]
		var ch []FieldChange
		if prev.Price != cur.Price || prev.PriceDisplay != cur.PriceDisplay {
			ch = append(ch, FieldChange{
				Field:    FieldPrice,
				OldValue: prev.PriceDisplay,
				NewValue: cur.PriceDisplay,
				OldPrice: prev.Price,
				NewPrice: cur.Price,
			})
		}
		if prev.Title != cur.Title {
			ch = append(ch, FieldChange{
				Field:    FieldTitle,
				OldValue: prev.Title,
				NewValue: cur.Title,
			})
		}
		if prev.Description != cur.Description {
			ch = append(ch, FieldChange{
				Field:    FieldDescription,
				OldValue: prev.Description,
				NewValue: cur.Description,
			})
		}
		if len(ch) > 0 {
			groups = append(groups, ChangeGroup{At: cur.At, Changes: ch})
		}
	}
	if len(groups) == 0 {
		return ListingChangesDelivery{}
	}
	return ListingChangesDelivery{Groups: groups}
}
