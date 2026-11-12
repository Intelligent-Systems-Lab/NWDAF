package sbi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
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
	s.forwardWithBody(c, processor.TrainingSubscribe, jsonMediaType, message.TrainingSubscription.Check)
}

func (s *Server) HandleReplaceMLModelTraining(c *gin.Context) {
	s.forwardWithBody(c, processor.TrainingUpdate, jsonMediaType, message.TrainingSubscription.Check)
}

func (s *Server) HandlePatchMLModelTraining(c *gin.Context) {
	s.forwardWithBody(c, processor.TrainingModify, mergePatchMediaType, message.TrainingSubscriptionPatch.Check)
}

func (s *Server) HandleDeleteMLModelTraining(c *gin.Context) {
	s.forward(c, processor.TrainingUnsubscribe, nil)
}
