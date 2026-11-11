package context

import (
	"bytes"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/free5gc/nwdaf/internal/logger"
)

// The NsmfEventExposure members that a local reference sets for itself and
// that are therefore not part of the match key (architecture section 9.5).
const (
	smfNotifURI = "notifUri"
	smfNotifID  = "notifId"
	smfExpiry   = "expiry"
	smfSubID    = "subId"
)

// SMFReference is a local reference: a subscription in the NsmfEventExposure
// format that a backend created at Go, served by a subscription that Go
// shares at an SMF (D4, architecture section 6).
type SMFReference struct {
	// ID is the subId that Go generated for the reference.
	ID string
	// NotifURI and NotifID are the notification URI and correlation ID of the
	// backend.
	NotifURI string
	NotifID  string
}

// SMFReferenceRequest is the body of a request that creates or renews a
// local reference: its members, and the values of notifUri, notifId and
// expiry among them.
type SMFReferenceRequest struct {
	Members  map[string]json.RawMessage
	NotifURI string
	NotifID  string
	Expiry   time.Time
}

// SMFSubscribe creates the shared subscription at the SMF with notifID as
// its notification correlation ID, and returns its URI and whether the SMF
// created it.
type SMFSubscribe func(notifID string) (uri string, created bool)

type smfReference struct {
	SMFReference
	// members are the request members other than the expiry.
	members      map[string]json.RawMessage
	expiry       time.Time
	timer        *time.Timer
	subscription *smfSubscription
}

type smfSubscription struct {
	key string
	// uri is the Location of the subscription at the SMF.
	uri string
	// notifID is the notifId Go gave the SMF; UPF notifications carry it as
	// their correlationId.
	notifID    string
	references map[string]*smfReference
}

// keyLock serializes the creations of one match key.
type keyLock struct {
	sync.Mutex
	holders int
}

// SMFSubscriptions holds the subscriptions that Go shares at SMFs and the
// local references that use them. It starts empty and keeps nothing across
// restarts (D18-2).
type SMFSubscriptions struct {
	mu         sync.Mutex
	byKey      map[string]*smfSubscription
	byNotifID  map[string]*smfSubscription
	references map[string]*smfReference
	creations  map[string]*keyLock
	// unsubscribe deletes the subscription at uri once it has no reference.
	unsubscribe func(uri string)
}

// NewSMFSubscriptions holds no subscription; unsubscribe deletes a shared
// subscription at the SMF once its last reference is gone, whether deleted,
// expired or answered 404 on a notification.
func NewSMFSubscriptions(unsubscribe func(uri string)) *SMFSubscriptions {
	return &SMFSubscriptions{
		byKey:       map[string]*smfSubscription{},
		byNotifID:   map[string]*smfSubscription{},
		references:  map[string]*smfReference{},
		creations:   map[string]*keyLock{},
		unsubscribe: unsubscribe,
	}
}

// Create adds a local reference to the subscription at the SMF of apiRoot
// with the same match key: apiRoot and the members other than notifUri,
// notifId, expiry and subId (architecture section 9.5, N6). When there is
// none, subscribe creates it, and Create returns false when the SMF did not.
// The creations of one match key run one at a time.
func (s *SMFSubscriptions) Create(
	apiRoot string,
	request SMFReferenceRequest,
	subscribe SMFSubscribe,
) (SMFReference, bool) {
	reference := newSMFReference(request)
	key := apiRoot + " " + string(canonical(request.Members, smfNotifURI, smfNotifID, smfExpiry, smfSubID))
	unlock := s.lockKey(key)
	defer unlock()

	s.mu.Lock()
	if subscription, shared := s.byKey[key]; shared {
		s.attach(subscription, reference)
		s.mu.Unlock()
		return reference.SMFReference, true
	}
	s.mu.Unlock()

	notifID := uuid.New().String()
	uri, created := subscribe(notifID)
	if !created {
		return SMFReference{}, false
	}
	subscription := &smfSubscription{key: key, uri: uri, notifID: notifID, references: map[string]*smfReference{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byKey[key] = subscription
	s.byNotifID[notifID] = subscription
	s.attach(subscription, reference)
	logger.CtxLog.Infof("Subscribed at SMF %s for the local reference %s", uri, reference.ID)
	return reference.SMFReference, true
}

// Renew sets the expiry of the reference id when the request members other
// than expiry and subId are those it was created with. It returns the
// members that differ, sorted, and false when the reference does not exist.
func (s *SMFSubscriptions) Renew(id string, request SMFReferenceRequest) ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reference, found := s.references[id]
	if !found {
		return nil, false
	}
	if differing := differingMembers(reference.members, request.Members); len(differing) > 0 {
		return differing, true
	}
	reference.expiry = request.Expiry
	reference.timer.Reset(time.Until(request.Expiry))
	return nil, true
}

// Delete removes the reference id and reports whether it existed.
func (s *SMFSubscriptions) Delete(id string) bool {
	s.mu.Lock()
	reference, found := s.references[id]
	if !found {
		s.mu.Unlock()
		return false
	}
	uri := s.detach(reference)
	s.mu.Unlock()
	if uri != "" {
		s.unsubscribe(uri)
	}
	return true
}

// References returns the references of the subscription whose notifId is
// correlationID, and false when there is no such subscription.
func (s *SMFSubscriptions) References(correlationID string) ([]SMFReference, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subscription, found := s.byNotifID[correlationID]
	if !found {
		return nil, false
	}
	references := make([]SMFReference, 0, len(subscription.references))
	for _, reference := range subscription.references {
		references = append(references, reference.SMFReference)
	}
	return references, true
}

func newSMFReference(request SMFReferenceRequest) *smfReference {
	reference := &smfReference{
		SMFReference: SMFReference{ID: uuid.New().String(), NotifURI: request.NotifURI, NotifID: request.NotifID},
		members:      map[string]json.RawMessage{},
		expiry:       request.Expiry,
	}
	for name, value := range request.Members {
		if name != smfExpiry {
			reference.members[name] = value
		}
	}
	return reference
}

// attach adds reference to subscription and starts its expiry; s.mu is held.
func (s *SMFSubscriptions) attach(subscription *smfSubscription, reference *smfReference) {
	reference.subscription = subscription
	subscription.references[reference.ID] = reference
	s.references[reference.ID] = reference
	reference.timer = time.AfterFunc(time.Until(reference.expiry), func() { s.expire(reference) })
}

// detach removes reference; s.mu is held. When it was the last reference of
// its subscription, the subscription is removed too and detach returns its
// URI to unsubscribe from.
func (s *SMFSubscriptions) detach(reference *smfReference) string {
	reference.timer.Stop()
	delete(s.references, reference.ID)
	subscription := reference.subscription
	delete(subscription.references, reference.ID)
	if len(subscription.references) > 0 {
		return ""
	}
	delete(s.byKey, subscription.key)
	delete(s.byNotifID, subscription.notifID)
	return subscription.uri
}

// expire removes reference when its expiry has passed; a reference renewed
// meanwhile waits for its new expiry.
func (s *SMFSubscriptions) expire(reference *smfReference) {
	s.mu.Lock()
	if s.references[reference.ID] != reference {
		s.mu.Unlock()
		return
	}
	if remaining := time.Until(reference.expiry); remaining > 0 {
		reference.timer.Reset(remaining)
		s.mu.Unlock()
		return
	}
	logger.CtxLog.Infof("The local reference %s expired", reference.ID)
	uri := s.detach(reference)
	s.mu.Unlock()
	if uri != "" {
		s.unsubscribe(uri)
	}
}

// lockKey waits until no other creation of key runs and returns the function
// that ends this one.
func (s *SMFSubscriptions) lockKey(key string) func() {
	s.mu.Lock()
	lock, found := s.creations[key]
	if !found {
		lock = &keyLock{}
		s.creations[key] = lock
	}
	lock.holders++
	s.mu.Unlock()
	lock.Lock()
	return func() {
		lock.Unlock()
		s.mu.Lock()
		defer s.mu.Unlock()
		if lock.holders--; lock.holders == 0 {
			delete(s.creations, key)
		}
	}
}

// canonical is the JSON of members without the excluded ones, with the keys
// of every object sorted.
func canonical(members map[string]json.RawMessage, excluded ...string) []byte {
	kept := make(map[string]any, len(members))
	for name, value := range members {
		kept[name] = canonicalValue(value)
	}
	for _, name := range excluded {
		delete(kept, name)
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		// Decoded JSON values always encode.
		return nil
	}
	return encoded
}

// canonicalValue decodes value keeping its numbers as written; json.Marshal
// sorts the keys of the objects in it.
func canonicalValue(value json.RawMessage) any {
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var decoded any
	if decoder.Decode(&decoded) != nil {
		return string(value)
	}
	return decoded
}

// differingMembers are the members other than expiry and subId whose JSON
// values differ between created and renewed, sorted.
func differingMembers(created, renewed map[string]json.RawMessage) []string {
	names := map[string]bool{}
	for name := range created {
		names[name] = true
	}
	for name := range renewed {
		names[name] = true
	}
	delete(names, smfExpiry)
	delete(names, smfSubID)
	var differing []string
	for name := range names {
		before, inCreated := created[name]
		after, inRenewed := renewed[name]
		if inCreated != inRenewed ||
			!bytes.Equal(canonical(map[string]json.RawMessage{name: before}),
				canonical(map[string]json.RawMessage{name: after})) {
			differing = append(differing, name)
		}
	}
	sort.Strings(differing)
	return differing
}
