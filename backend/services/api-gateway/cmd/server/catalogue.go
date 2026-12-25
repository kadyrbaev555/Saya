package main

import (
	"github.com/gin-gonic/gin"
	auth "saya/contracts/auth/v1"
	sp "saya/contracts/support/v1"
)

// registerCatalogue serves public contacts. Reading them needs no account.
func registerCatalogue(r *gin.Engine, service sp.SupportClient, client auth.AuthClient, authenticate gin.HandlerFunc, fail func(*gin.Context, error)) {
	base := "/api/v1/support/organizations"
	list := func(review bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			v, err := service.List(c.Request.Context(), &sp.ListRequest{Kind: c.Query("kind"), City: c.Query("city"), Review: review})
			if err != nil {
				fail(c, err)
				return
			}
			items := make([]gin.H, 0, len(v.Items))
			for _, o := range v.Items {
				phones := make([]gin.H, 0, len(o.Phones))
				for _, p := range o.Phones {
					phones = append(phones, gin.H{"number": p.Number, "label": p.Label})
				}
				row := gin.H{"id": o.Id, "name": o.Name, "city": o.City, "address": o.Address, "phones": phones, "url": o.Url, "hours": o.Hours, "conditions": o.Conditions, "source": o.Source, "source_date": o.SourceDate, "checked_on": o.CheckedOn, "phone_confirmed_on": o.PhoneConfirmedOn, "stale": o.Stale}
				if review {
					row["hidden"] = o.Hidden
				}
				items = append(items, row)
			}
			c.JSON(200, gin.H{"items": items})
		}
	}
	admin := adminOnly(client, fail)
	r.GET(base, list(false))
	r.GET(base+"/review", authenticate, admin, list(true))
	for _, action := range []string{"confirm", "hide", "show"} {
		r.POST(base+"/:id/"+action, authenticate, admin, func(c *gin.Context) {
			if _, err := service.Review(c.Request.Context(), &sp.ReviewRequest{Id: c.Param("id"), Action: action}); err != nil {
				fail(c, err)
				return
			}
			c.Status(204)
		})
	}
}
