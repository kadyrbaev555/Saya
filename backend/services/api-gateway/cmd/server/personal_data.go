package main

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	pb "saya/contracts/auth/v1"
	wp "saya/contracts/workflow/v1"
)

// maxExport bounds one part of the export; a year of long surveys is smaller.
const maxExport = 32 << 20

// registerPersonalData lets people read and delete what is stored about them.
// forget clears the session cookies of a deleted account.
func registerPersonalData(r *gin.Engine, auth pb.AuthClient, survey wp.SurveyClient, assessment wp.AssessmentClient, authenticate gin.HandlerFunc, fail func(*gin.Context, error), forget func(*gin.Context)) {
	done := func(c *gin.Context, err error) {
		if err != nil {
			fail(c, err)
			return
		}
		c.Status(204)
	}
	r.GET("/api/v1/users/me/export", authenticate, func(c *gin.Context) {
		ctx, user, limit := c.Request.Context(), c.GetString("user_id"), grpc.MaxCallRecvMsgSize(maxExport)
		account, err := auth.Export(ctx, &pb.Identity{UserId: user})
		if err != nil {
			fail(c, err)
			return
		}
		surveys, err := survey.Export(ctx, &wp.Owner{UserId: user}, limit)
		if err != nil {
			fail(c, err)
			return
		}
		assessments, err := assessment.Export(ctx, &wp.Owner{UserId: user}, limit)
		if err != nil {
			fail(c, err)
			return
		}
		c.Header("Content-Disposition", `attachment; filename="saya-data.json"`)
		c.JSON(200, gin.H{"exported_at": time.Now().UTC(), "account": json.RawMessage(account.Json), "surveys": json.RawMessage(surveys.Json), "assessments": json.RawMessage(assessments.Json)})
	})
	r.POST("/api/v1/assessments/:id/delete", authenticate, func(c *gin.Context) {
		if uuid.Validate(c.Param("id")) != nil {
			c.Status(400)
			return
		}
		_, err := assessment.Delete(c.Request.Context(), &wp.OwnedID{Id: c.Param("id"), UserId: c.GetString("user_id")})
		done(c, err)
	})
	r.POST("/api/v1/surveys/delete", authenticate, func(c *gin.Context) {
		_, err := assessment.Erase(c.Request.Context(), &wp.EraseRequest{UserId: c.GetString("user_id")})
		done(c, err)
	})
	r.POST("/api/v1/users/me/delete", authenticate, func(c *gin.Context) {
		var body struct {
			Password string `json:"password"`
		}
		if c.ShouldBindJSON(&body) != nil || body.Password == "" {
			c.Status(400)
			return
		}
		_, err := auth.DeleteAccount(c.Request.Context(), &pb.AccountDeletion{UserId: c.GetString("user_id"), Password: body.Password})
		if err == nil {
			forget(c)
		}
		done(c, err)
	})
}
