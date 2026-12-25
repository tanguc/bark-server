package apns

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/mritd/logger"
	"github.com/sideshow/apns2"
	"github.com/sideshow/apns2/payload"
	"github.com/sideshow/apns2/token"
	"golang.org/x/net/http2"
)

type PushMessage struct {
	Id          string `form:"id,omitempty" json:"id,omitempty" xml:"id,omitempty" query:"id,omitempty"`
	DeviceToken string `form:"-" json:"-" xml:"-" query:"-"`
	DeviceType  string `form:"-" json:"-" xml:"-" query:"-"`
	DeviceKey   string `form:"device_key,omitempty" json:"device_key,omitempty" xml:"device_key,omitempty" query:"device_key,omitempty"`
	Subtitle    string `form:"subtitle,omitempty" json:"subtitle,omitempty" xml:"subtitle,omitempty" query:"subtitle,omitempty"`
	Title       string `form:"title,omitempty" json:"title,omitempty" xml:"title,omitempty" query:"title,omitempty"`
	Body        string `form:"body,omitempty" json:"body,omitempty" xml:"body,omitempty" query:"body,omitempty"`
	// ios notification sound(system sound please refer to http://iphonedevwiki.net/index.php/AudioServices)
	Sound     string                 `form:"sound,omitempty" json:"sound,omitempty" xml:"sound,omitempty" query:"sound,omitempty"`
	ExtParams map[string]interface{} `form:"ext_params,omitempty" json:"ext_params,omitempty" xml:"ext_params,omitempty" query:"ext_params,omitempty"`
}

// Check if it's an empty message, empty messages might be silent push notifications
func (p PushMessage) IsEmptyAlert() bool {
	return p.Title == "" && p.Body == "" && p.Subtitle == ""
}

func (p PushMessage) IsDelete() bool {
	val := p.ExtParams["delete"]
	return val == "1" || val == 1 || val == 1.0
}

const PayloadMaximum = 4096

// identity is the Apple key that signs the pushes and the app they go to.
type identity struct {
	key, keyID, teamID, topic string
}

// the App Store app, used when no key of our own is set
var upstream = identity{key: apnsPrivateKey, keyID: "LH4T9V5U4R", teamID: "5U8LBRXG3A", topic: "me.fin.bark"}

var current = upstream

// loadIdentity reads our own key. All four variables go together: with only some of them set, Apple
// would refuse every push, so that is an error.
func loadIdentity(getenv func(string) string) (identity, error) {
	file := getenv("BARK_SERVER_APNS_KEY_FILE")
	id := identity{
		keyID:  getenv("BARK_SERVER_APNS_KEY_ID"),
		teamID: getenv("BARK_SERVER_APNS_TEAM_ID"),
		topic:  getenv("BARK_SERVER_APNS_TOPIC"),
	}
	if file == "" && id == (identity{}) {
		return upstream, nil
	}
	if file == "" || id.keyID == "" || id.teamID == "" || id.topic == "" {
		return identity{}, fmt.Errorf("set all of BARK_SERVER_APNS_KEY_FILE, _KEY_ID, _TEAM_ID and _TOPIC, or none")
	}
	key, err := os.ReadFile(file)
	if err != nil {
		return identity{}, err
	}
	id.key = string(key)
	return id, nil
}

var clients = make(chan *apns2.Client, 1)

// Initialize APNS client pool
func init() {
	id, err := loadIdentity(os.Getenv)
	if err != nil {
		logger.Fatalf("failed to load the APNS key: %v", err)
	}
	current = id
	ReCreateAPNS(1)
}

func ReCreateAPNS(maxClientCount int) error {
	if maxClientCount < 1 {
		return fmt.Errorf("invalid number of clients")
	}

	authKey, err := token.AuthKeyFromBytes([]byte(current.key))
	if err != nil {
		logger.Fatalf("failed to create APNS auth key: %v", err)
	}

	var rootCAs *x509.CertPool
	if runtime.GOOS == "windows" {
		rootCAs = x509.NewCertPool()
	} else {
		rootCAs, err = x509.SystemCertPool()
		if err != nil {
			logger.Fatalf("failed to get rootCAs: %v", err)
		}
	}

	for _, ca := range apnsCAs {
		rootCAs.AppendCertsFromPEM([]byte(ca))
	}

	clients = make(chan *apns2.Client, maxClientCount)

	for i := 0; i < min(runtime.NumCPU(), maxClientCount); i++ {
		client := &apns2.Client{
			Token: &token.Token{
				AuthKey: authKey,
				KeyID:   current.keyID,
				TeamID:  current.teamID,
			},
			HTTPClient: &http.Client{
				Transport: &http2.Transport{
					DialTLS: apns2.DialTLS,
					TLSClientConfig: &tls.Config{
						RootCAs: rootCAs,
					},
				},
				Timeout: apns2.HTTPClientTimeout,
			},
			Host: apns2.HostProduction,
		}
		logger.Infof("create apns client: %d", i)
		clients <- client
	}

	logger.Info("init apns client success...")
	return nil
}

func Push(msg *PushMessage) (code int, err error) {
	pl := payload.NewPayload().MutableContent()
	pushType := apns2.PushTypeAlert
	if msg.IsDelete() {
		// Silent push notification
		pl = pl.ContentAvailable()
		pushType = apns2.PushTypeBackground
	} else {
		// Regular push notification
		pl = pl.AlertTitle(msg.Title).
			AlertSubtitle(msg.Subtitle).
			AlertBody(msg.Body).
			Sound(msg.Sound).
			Category("myNotificationCategory")
		group, exist := msg.ExtParams["group"]
		if exist {
			// JSON callers can send a non-string group; a type assertion here panics
			pl = pl.ThreadID(fmt.Sprint(group))
		}
	}

	for k, v := range msg.ExtParams {
		// Change all parameter names to lowercase to prevent inconsistent capitalization
		pl.Custom(strings.ToLower(k), fmt.Sprintf("%v", v))
	}

	client := <-clients // grab a client from the pool
	clients <- client   // add the client back to the pool

	notificationTopic := current.topic
	if msg.DeviceType == "watchos" {
		notificationTopic += ".watch"
	}

	resp, err := client.Push(&apns2.Notification{
		CollapseID:  msg.Id,
		DeviceToken: msg.DeviceToken,
		Topic:       notificationTopic,
		Payload:     pl,
		Expiration:  time.Now().Add(24 * time.Hour),
		PushType:    pushType,
	})
	if err != nil {
		return 500, err
	}
	if resp.StatusCode != 200 {
		return resp.StatusCode, fmt.Errorf("%s", resp.Reason)
	}
	return 200, nil
}
