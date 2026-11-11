package sbi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	wire "github.com/free5gc/nwdaf/internal/compat/mlmodeltraining"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/openapi/models"
)

func (s *Server) getMLModelTrainingRoutes() []Route {
	return []Route{
		{
			Name: "CreateNWDAFMLModelTrainingSubscription", Method: http.MethodPost,
			Pattern: "/subscriptions", APIFunc: s.HandleCreateMLModelTraining,
		},
		{
			Name: "ReplaceNWDAFMLModelTrainingSubscription", Method: http.MethodPut,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleReplaceMLModelTraining,
		},
		{
			Name: "PatchNWDAFMLModelTrainingSubscription", Method: http.MethodPatch,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandlePatchMLModelTraining,
		},
		{
			Name: "DeleteNWDAFMLModelTrainingSubscription", Method: http.MethodDelete,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleDeleteMLModelTraining,
		},
	}
}

func (s *Server) HandleCreateMLModelTraining(c *gin.Context) {
	s.forwardWithBody(c, processor.TrainingSubscribe, "application/json",
		checkBody(wire.ParseNwdafMLModelTrainSubsc), mlModelTrainingRequestProblem)
}

func (s *Server) HandleReplaceMLModelTraining(c *gin.Context) {
	s.forwardWithBody(c, processor.TrainingUpdate, "application/json",
		checkBody(wire.ParseNwdafMLModelTrainSubsc), mlModelTrainingRequestProblem)
}

func (s *Server) HandlePatchMLModelTraining(c *gin.Context) {
	s.forwardWithBody(c, processor.TrainingModify, "application/merge-patch+json",
		checkBody(wire.ParseNwdafMLModelTrainSubscPatch), mlModelTrainingRequestProblem)
}

func (s *Server) HandleDeleteMLModelTraining(c *gin.Context) {
	s.forward(c, processor.TrainingUnsubscribe, nil)
}

func mlModelTrainingRequestProblem(err error) *models.ProblemDetails {
	if problem, ok := wire.ProblemDetailsForValidation(err); ok {
		return problem
	}
	return nil
}
