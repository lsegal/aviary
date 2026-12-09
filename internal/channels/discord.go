package channels

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"github.com/lsegal/aviary/internal/config"
)

// DiscordChannel connects to Discord using a bot token.
type DiscordChannel struct {
	token         string
	allowFrom     []config.AllowFromEntry
	model         string
	fallbacks     []string
	disabledTools []string

	session         *discordgo.Session
	handler         func(IncomingMessage)
	groupLogHandler func(IncomingMessage)
	reactionHandler func(IncomingReaction)
	handlerMu       sync.RWMutex
	stopOnce        sync.Once
	done            chan struct{}
	seenMessages    receipts
	logSinkMu       sync.RWMutex
	logSink         *LogSink

	// openSession and closeSession connect and disconnect the gateway
	// session. They default to the discordgo methods; tests replace them.
	openSession  func(*discordgo.Session) error
	closeSession func(*discordgo.Session) error
}

// NewDiscordChannel creates a DiscordChannel with the given bot token.
func NewDiscordChannel(token string, allowFrom []config.AllowFromEntry, model string, fallbacks []string) *DiscordChannel {
	return &DiscordChannel{
		token:     token,
		allowFrom: allowFrom,
		model:     model,
		fallbacks: fallbacks,
		done:      make(chan struct{}),
	}
}

// SetLogSink attaches a LogSink that receives Discord connection/runtime logs.
func (c *DiscordChannel) SetLogSink(s *LogSink) {
	c.logSinkMu.Lock()
	c.logSink = s
	c.logSinkMu.Unlock()
}

func (c *DiscordChannel) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	c.logSinkMu.RLock()
	sink := c.logSink
	c.logSinkMu.RUnlock()
	if sink != nil {
		sink.Write(time.Now().UTC().Format(time.RFC3339) + " " + line)
	}
}

// OnMessage registers a callback for incoming messages.
func (c *DiscordChannel) OnMessage(fn func(IncomingMessage)) {
	c.handlerMu.Lock()
	defer c.handlerMu.Unlock()
	c.handler = fn
}

// OnGroupChatMessage registers a callback invoked for all group messages before
// allowFrom filtering, enabling a full channel transcript to be maintained.
func (c *DiscordChannel) OnGroupChatMessage(fn func(IncomingMessage)) {
	c.handlerMu.Lock()
	defer c.handlerMu.Unlock()
	c.groupLogHandler = fn
}

// Send posts a message to a Discord channel by ID.
func (c *DiscordChannel) Send(channelID, text string) error {
	if c.session == nil {
		return fmt.Errorf("discord: not connected")
	}
	_, err := c.session.ChannelMessageSend(channelID, text)
	return err
}

// SendAndGetID posts a message and returns the Discord message ID, which can
// later be passed to EditMessage.
func (c *DiscordChannel) SendAndGetID(channelID, text string) (string, error) {
	if c.session == nil {
		return "", fmt.Errorf("discord: not connected")
	}
	msg, err := c.session.ChannelMessageSend(channelID, text)
	if err != nil {
		return "", err
	}
	return msg.ID, nil
}

// SendReplyAndGetID posts text as a native reply to target, referencing it
// so Discord shows the quoted message, and returns the new message's ID.
// The reply is sent as a plain message if target no longer exists.
func (c *DiscordChannel) SendReplyAndGetID(channelID string, target ReplyTarget, text string) (string, error) {
	if c.session == nil {
		return "", fmt.Errorf("discord: not connected")
	}
	msg, err := c.session.ChannelMessageSendComplex(channelID, discordReply(channelID, target, text))
	if err != nil {
		return "", err
	}
	return msg.ID, nil
}

// discordReply is the message that sends text as a reply to target.
func discordReply(channelID string, target ReplyTarget, text string) *discordgo.MessageSend {
	failIfNotExists := false
	return &discordgo.MessageSend{
		Content: text,
		Reference: &discordgo.MessageReference{
			MessageID:       target.MessageID,
			ChannelID:       channelID,
			FailIfNotExists: &failIfNotExists,
		},
	}
}

// EditMessage updates a previously posted Discord message in place.
func (c *DiscordChannel) EditMessage(channelID, msgID, text string) error {
	if c.session == nil {
		return fmt.Errorf("discord: not connected")
	}
	_, err := c.session.ChannelMessageEditComplex(discordgo.NewMessageEdit(channelID, msgID).SetContent(text))
	return err
}

// SendMedia sends a file attachment with an optional caption to a Discord channel.
func (c *DiscordChannel) SendMedia(channelID, caption, filePath string) error {
	if c.session == nil {
		return fmt.Errorf("discord: not connected")
	}
	if strings.TrimSpace(filePath) == "" {
		return fmt.Errorf("discord: file path is required")
	}

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close() //nolint:errcheck

	name := filepath.Base(filePath)
	_, err = c.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content: strings.TrimSpace(caption),
		Files: []*discordgo.File{{
			Name:   name,
			Reader: file,
		}},
	})
	return err
}

// Start opens the Discord WebSocket connection.
func (c *DiscordChannel) Start(ctx context.Context) error {
	c.logf("discord: starting session")
	s, err := discordgo.New("Bot " + c.token)
	if err != nil {
		c.logf("discord: creating session failed: %v", err)
		return fmt.Errorf("discord: creating session: %w", err)
	}
	c.session = s

	s.AddHandler(c.onMessageCreate)
	s.AddHandler(c.onMessageUpdate)
	s.AddHandler(c.onReactionAdd)
	s.AddHandler(c.onReactionRemove)

	s.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsDirectMessages | discordgo.IntentsMessageContent |
		discordgo.IntentsGuildMessageReactions | discordgo.IntentsDirectMessageReactions
	open := c.openSession
	if open == nil {
		open = (*discordgo.Session).Open
	}
	if err := open(s); err != nil {
		c.logf("discord: opening session failed: %v", err)
		return fmt.Errorf("discord: opening session: %w", err)
	}
	c.logf("discord: session connected")

	// Block until context is done.
	select {
	case <-ctx.Done():
		c.logf("discord: context cancelled")
	case <-c.done:
		c.logf("discord: stop requested")
	}
	closeFn := c.closeSession
	if closeFn == nil {
		closeFn = (*discordgo.Session).Close
	}
	err = closeFn(s)
	if err != nil {
		c.logf("discord: close failed: %v", err)
	} else {
		c.logf("discord: session closed")
	}
	return err
}

// Stop disconnects from Discord.
func (c *DiscordChannel) Stop() {
	c.stopOnce.Do(func() { close(c.done) })
}

func (c *DiscordChannel) onMessageCreate(_ *discordgo.Session, m *discordgo.MessageCreate) {
	if m == nil {
		return
	}
	c.handleMessage(m.Message, c.discordBotUserID())
}

func (c *DiscordChannel) onMessageUpdate(_ *discordgo.Session, m *discordgo.MessageUpdate) {
	if m == nil {
		return
	}
	c.handleMessage(discordUpdatedMessage(m), c.discordBotUserID())
}

// discordUpdatedMessage returns the message carried by a MESSAGE_UPDATE event,
// filling in the author, channel, and guild from the cached pre-update message
// when Discord omitted them from the partial update.
func discordUpdatedMessage(m *discordgo.MessageUpdate) *discordgo.Message {
	msg := m.Message
	if msg == nil {
		msg = &discordgo.Message{}
	}
	if m.BeforeUpdate != nil {
		if msg.Author == nil {
			msg.Author = m.BeforeUpdate.Author
		}
		if msg.ChannelID == "" {
			msg.ChannelID = m.BeforeUpdate.ChannelID
		}
		if msg.GuildID == "" {
			msg.GuildID = m.BeforeUpdate.GuildID
		}
	}
	return msg
}

func (c *DiscordChannel) discordBotUserID() string {
	if c.session == nil || c.session.State == nil || c.session.State.User == nil {
		return ""
	}
	return c.session.State.User.ID
}

func (c *DiscordChannel) handleMessage(msg *discordgo.Message, botUserID string) bool {
	if msg == nil || msg.Author == nil || msg.Author.Bot || (strings.TrimSpace(msg.Content) == "" && len(msg.Attachments) == 0) {
		return false
	}
	// Discord sends MESSAGE_UPDATE for changes other than an edit, such as a
	// link's embed loading, and replays events when a session resumes. Only a
	// message whose content changed starts another run.
	if c.seenMessages.seen(fmt.Sprintf("%s\x00%s\x00%d\x00%s", msg.ChannelID, msg.ID, len(msg.Attachments), msg.Content)) {
		return false
	}

	// Messages sent in a guild channel have a non-empty GuildID.
	isGroup := msg.GuildID != ""

	receivedAt := time.Now().UTC()
	if !msg.Timestamp.IsZero() {
		receivedAt = msg.Timestamp.UTC()
	}
	wasMentioned := discordMentionsUser(msg.Mentions, botUserID)
	senderName := firstNonEmpty(msg.Author.GlobalName, msg.Author.Username)

	// Log all group messages before allowFrom filtering.
	if isGroup {
		c.logGroupMessage(IncomingMessage{
			Type:       "discord",
			From:       msg.Author.ID,
			SenderName: senderName,
			Channel:    msg.ChannelID,
			Text:       msg.Content,
			ReceivedAt: receivedAt,
		})
	}

	result := checkAllowed(c.allowFrom, msg.Author.ID, msg.ChannelID, msg.Content, isGroup, botUserID, wasMentioned)
	if !result.allowed {
		c.logf("discord: ignored message from=%s channel=%s", msg.Author.ID, msg.ChannelID)
		return false
	}

	c.handlerMu.RLock()
	fn := c.handler
	c.handlerMu.RUnlock()
	if fn != nil {
		im := IncomingMessage{
			Type:          "discord",
			Attachments:   discordAttachments(msg.Attachments),
			From:          msg.Author.ID,
			SenderName:    senderName,
			Channel:       msg.ChannelID,
			MessageID:     msg.ID,
			Text:          msg.Content,
			ReceivedAt:    receivedAt,
			RestrictTools: result.restrictTools,
			DisabledTools: c.disabledTools,
			Model:         result.model,
			Fallbacks:     result.fallbacks,
		}
		if ref := msg.MessageReference; ref != nil && ref.MessageID != "" && ref.Type == discordgo.MessageReferenceTypeDefault {
			im.ReplyToMessageID = ref.MessageID
		}
		if quoted := msg.ReferencedMessage; quoted != nil {
			if quoted.Author != nil {
				im.QuoteAuthor = firstNonEmpty(quoted.Author.GlobalName, quoted.Author.Username)
			}
			im.QuoteText = quoted.Content
		}
		if im.Model == "" {
			im.Model = c.model
		}
		if len(im.Fallbacks) == 0 {
			im.Fallbacks = c.fallbacks
		}
		fn(im)
	} else {
		c.logf("discord: no message handler registered for from=%s", msg.Author.ID)
		slog.Debug("discord: no handler registered", "from", msg.Author.ID)
	}
	return true
}

// logGroupMessage forwards msg to the group log handler, if one is set.
func (c *DiscordChannel) logGroupMessage(msg IncomingMessage) {
	c.handlerMu.RLock()
	logFn := c.groupLogHandler
	c.handlerMu.RUnlock()
	if logFn != nil {
		logFn(msg)
	}
}

func discordAttachments(attachments []*discordgo.MessageAttachment) []Attachment {
	var out []Attachment
	for _, attachment := range attachments {
		if attachment == nil {
			continue
		}
		sourceURL := firstNonEmpty(attachment.URL, attachment.ProxyURL)
		if sourceURL == "" {
			continue
		}
		att, err := ingestRemoteMedia(context.Background(), "discord", sourceURL, attachment.Filename, attachment.ContentType, nil)
		if err != nil {
			slog.Warn("discord: failed to ingest attachment", "file", attachment.Filename, "err", err)
			att = failedAttachment(attachment.Filename, attachment.ContentType, int64(attachment.Size), err)
		}
		out = append(out, att)
	}
	return out
}

func discordMentionsUser(mentions []*discordgo.User, userID string) bool {
	if userID == "" {
		return false
	}
	for _, mention := range mentions {
		if mention != nil && mention.ID == userID {
			return true
		}
	}
	return false
}

// OnReaction registers a callback for reactions on messages.
func (c *DiscordChannel) OnReaction(fn func(IncomingReaction)) {
	c.handlerMu.Lock()
	defer c.handlerMu.Unlock()
	c.reactionHandler = fn
}

func (c *DiscordChannel) onReactionAdd(_ *discordgo.Session, r *discordgo.MessageReactionAdd) {
	if r == nil || r.MessageReaction == nil {
		return
	}
	name := ""
	if r.Member != nil && r.Member.User != nil {
		name = firstNonEmpty(r.Member.Nick, r.Member.User.GlobalName, r.Member.User.Username)
	}
	c.handleReaction(r.MessageReaction, name, false)
}

func (c *DiscordChannel) onReactionRemove(_ *discordgo.Session, r *discordgo.MessageReactionRemove) {
	if r == nil || r.MessageReaction == nil {
		return
	}
	c.handleReaction(r.MessageReaction, "", true)
}

// handleReaction reports a reaction from an allowed user. The bot's own
// reactions are ignored.
func (c *DiscordChannel) handleReaction(r *discordgo.MessageReaction, senderName string, remove bool) {
	if r.UserID == "" || r.MessageID == "" || r.ChannelID == "" || r.Emoji.Name == "" {
		return
	}
	if bot := c.discordBotUserID(); bot != "" && r.UserID == bot {
		return
	}
	if !checkAllowedReplyContinuation(c.allowFrom, r.UserID, r.ChannelID, r.GuildID != "").allowed {
		return
	}
	c.handlerMu.RLock()
	fn := c.reactionHandler
	c.handlerMu.RUnlock()
	if fn == nil {
		return
	}
	emoji := r.Emoji.Name
	if r.Emoji.ID != "" {
		// A custom emoji has no Unicode form.
		emoji = ":" + r.Emoji.Name + ":"
	}
	fn(IncomingReaction{
		Type:            "discord",
		From:            r.UserID,
		SenderName:      firstNonEmpty(senderName, r.UserID),
		Channel:         r.ChannelID,
		TargetMessageID: r.MessageID,
		Emoji:           emoji,
		Remove:          remove,
		Prompt:          true,
		ReceivedAt:      time.Now().UTC(),
	})
}

// SendReaction adds or removes the bot's reaction on a Discord message.
func (c *DiscordChannel) SendReaction(channel string, target ReactionTarget, emoji string, remove bool) error {
	if c.session == nil {
		return fmt.Errorf("discord: not connected")
	}
	if remove {
		return c.session.MessageReactionRemove(channel, target.MessageID, emoji, "@me")
	}
	return c.session.MessageReactionAdd(channel, target.MessageID, emoji)
}
