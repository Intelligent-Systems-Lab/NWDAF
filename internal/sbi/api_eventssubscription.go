package sbi

import (
	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/logger"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
)

// HandleCreateSubscription handles POST /subscriptions
func (s *Server) HandleCreateSubscription(c *gin.Context) {
	logger.SBILog.Info("Handle CreateSubscription")
	s.forwardWithBody(c, processor.EventsSubscribe, jsonMediaType, message.EventsSubscriptionCreation)
}

// HandleUpdateSubscription handles PUT /subscriptions/:subscriptionId
func (s *Server) HandleUpdateSubscription(c *gin.Context) {
	logger.SBILog.Infof("Handle UpdateSubscription: sub=%s", c.Param("subscriptionId"))
	s.forwardWithBody(c, processor.EventsUpdate, jsonMediaType, message.EventsSubscriptionRequest)
}

// HandleDeleteSubscription handles DELETE /subscriptions/:subscriptionId
func (s *Server) HandleDeleteSubscription(c *gin.Context) {
	logger.SBILog.Infof("Handle DeleteSubscription: sub=%s", c.Param("subscriptionId"))
	s.forward(c, processor.EventsUnsubscribe, nil)
}
