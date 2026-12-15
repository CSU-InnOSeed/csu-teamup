package application

import (
	"context"
	"errors"
	"time"

	"csu-teamup/internal/modules/chat/domain"
	chatstore "csu-teamup/internal/modules/chat/infrastructure"
	storage "csu-teamup/internal/platform/postgres"
	"csu-teamup/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Start opens (or reuses) the private conversation between the caller and the
// recruitment owner. It is safe to call repeatedly: the pair is unique per
// recruitment and the second call returns the existing conversation.
func (s *Service) Start(ctx context.Context, user, recruitment shared.ID) (ConversationView, bool, error) {
	return s.start(ctx, user, recruitment, 0)
}

func (s *Service) StartForApplication(ctx context.Context, user, application shared.ID) (ConversationView, bool, error) {
	return s.start(ctx, user, 0, application)
}

func (s *Service) start(ctx context.Context, user, recruitment, application shared.ID) (ConversationView, bool, error) {
	if user == 0 || (recruitment == 0 && application == 0) {
		return ConversationView{}, false, shared.ErrMissing
	}
	if err := s.limit(ctx, "chat-start:"+shared.Number(user), time.Minute, 20); err != nil {
		return ConversationView{}, false, err
	}
	var view ConversationView
	created := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(storage.TeamWriteLock).Error; err != nil {
			return err
		}
		if err := s.Account.RequireActive(tx, user); err != nil {
			return err
		}
		var target shared.ID
		if application != 0 {
			var err error
			recruitment, target, err = s.Recruitment.ApplicantForChat(tx, user, application)
			if err != nil {
				return err
			}
		}
		r, _, err := s.Recruitment.Readable(tx, user, recruitment)
		if err != nil {
			return err
		}
		if target == 0 {
			target = r.OwnerID
		}
		if target == user {
			return shared.Problem(422, "cannot_message_self")
		}
		if err := requireContact(tx, user, target, r.ID); err != nil {
			return err
		}
		a, b := domain.NormalizePair(user, target)
		var existing domain.ChatConversation
		err = tx.Take(&existing, "recruitment_id = ? AND user_a_id = ? AND user_b_id = ?", recruitment, a, b).Error
		if err == nil {
			existing.RecruitmentTitle = r.Title
			view, err = s.view(tx, existing, user)
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		next := domain.ChatConversation{ID: s.ID(), RecruitmentID: recruitment, RecruitmentTitle: r.Title,
			UserAID: a, UserBID: b, InitiatedBy: user}
		write := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&next)
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected == 0 {
			if err := tx.Take(&existing, "recruitment_id = ? AND user_a_id = ? AND user_b_id = ?", recruitment, a, b).Error; err != nil {
				return err
			}
			existing.RecruitmentTitle = r.Title
			view, err = s.view(tx, existing, user)
			return err
		}
		created = true
		now := shared.Now()
		participants := []domain.ChatParticipant{
			{ConversationID: next.ID, UserID: a, CreatedAt: now},
			{ConversationID: next.ID, UserID: b, CreatedAt: now},
		}
		if err := tx.Create(&participants).Error; err != nil {
			return err
		}
		view, err = s.view(tx, next, user)
		return err
	})
	if err != nil {
		return ConversationView{}, false, err
	}
	if created && s.Realtime != nil {
		s.Realtime.ConversationCreated(view.Peer.ID, view.ID, view.RecruitmentID, user)
	}
	return view, created, nil
}

// Conversations lists the caller's conversations, most recent activity first.
func (s *Service) Conversations(ctx context.Context, user shared.ID, limit, offset int) ([]ConversationView, error) {
	if user == 0 {
		return nil, shared.ErrMissing
	}
	db := s.DB.WithContext(ctx)
	rows, err := chatstore.ListConversations(db, user, limit, offset)
	if err != nil {
		return nil, err
	}
	ids := make([]shared.ID, 0, len(rows))
	recruitmentIDs := make([]shared.ID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		recruitmentIDs = append(recruitmentIDs, row.RecruitmentID)
	}
	titles, err := s.Recruitment.ReadableTitles(db, user, recruitmentIDs)
	if err != nil {
		return nil, err
	}
	unread, err := chatstore.UnreadCounts(db, user, ids)
	if err != nil {
		return nil, err
	}
	items := make([]ConversationView, 0, len(rows))
	for _, row := range rows {
		row.RecruitmentTitle = titles[row.RecruitmentID]
		item, err := s.decorate(db, user, ConversationView{ChatConversation: row.ChatConversation, Muted: row.Muted,
			MyLastReadMessageID: row.MyLastRead, PeerLastReadMessageID: row.PeerLastRead, UnreadCount: unread[row.ID]})
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// Conversation returns one conversation for a participant.
func (s *Service) Conversation(ctx context.Context, user, id shared.ID) (ConversationView, error) {
	if user == 0 || id == 0 {
		return ConversationView{}, shared.ErrMissing
	}
	db := s.DB.WithContext(ctx)
	c, err := chatstore.ConversationFor(db, user, id)
	if err != nil {
		return ConversationView{}, err
	}
	titles, err := s.Recruitment.ReadableTitles(db, user, []shared.ID{c.RecruitmentID})
	if err != nil {
		return ConversationView{}, err
	}
	c.RecruitmentTitle = titles[c.RecruitmentID]
	return s.view(db, c, user)
}

func (s *Service) view(db *gorm.DB, c domain.ChatConversation, user shared.ID) (ConversationView, error) {
	peer := c.Peer(user)
	if peer == 0 {
		return ConversationView{}, shared.ErrMissing
	}
	mine, err := chatstore.Participant(db, c.ID, user)
	if err != nil {
		return ConversationView{}, err
	}
	theirs, err := chatstore.Participant(db, c.ID, peer)
	if err != nil {
		return ConversationView{}, err
	}
	var unread int64
	if err := db.Model(&domain.ChatMessage{}).
		Where("conversation_id = ? AND sender_id <> ? AND id > ?", c.ID, user, mine.LastReadMessageID).
		Count(&unread).Error; err != nil {
		return ConversationView{}, err
	}
	return s.decorate(db, user, ConversationView{ChatConversation: c, Muted: mine.Muted, MyLastReadMessageID: mine.LastReadMessageID,
		PeerLastReadMessageID: theirs.LastReadMessageID, UnreadCount: unread})
}

// Messages returns one page of history in ascending ID order. before moves
// toward older messages, after toward newer ones, and neither starts from the
// newest page.
func (s *Service) Messages(ctx context.Context, user, id, before, after shared.ID, limit int) (MessagePage, error) {
	if user == 0 || id == 0 {
		return MessagePage{}, shared.ErrMissing
	}
	if before != 0 && after != 0 {
		return MessagePage{}, shared.ErrInvalid
	}
	if limit < 1 {
		limit = 30
	}
	limit = min(limit, 100)
	db := s.DB.WithContext(ctx)
	if _, err := chatstore.ConversationFor(db, user, id); err != nil {
		return MessagePage{}, err
	}
	// Cursors must come from this conversation; otherwise a stray ID could
	// silently skip a whole page.
	for _, cursor := range []shared.ID{before, after} {
		if cursor == 0 {
			continue
		}
		if _, err := chatstore.MessageFor(db, id, cursor); err != nil {
			return MessagePage{}, err
		}
	}
	items, more, err := chatstore.Messages(db, id, before, after, limit)
	if err != nil {
		return MessagePage{}, err
	}
	if items == nil {
		items = []domain.ChatMessage{}
	}
	return MessagePage{Items: items, HasMore: more}, nil
}

// Read advances the caller's read cursor. A zero message ID means "read up to
// the newest message". The cursor never moves backwards.
func (s *Service) Read(ctx context.Context, user, id, messageID shared.ID) error {
	if user == 0 || id == 0 {
		return shared.ErrMissing
	}
	var peer, lastRead shared.ID
	changed := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var c domain.ChatConversation
		if err := storage.Lock(tx, &c, id); err != nil {
			return err
		}
		if !c.Participates(user) {
			return shared.ErrMissing
		}
		peer = c.Peer(user)
		var p domain.ChatParticipant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&p, "conversation_id = ? AND user_id = ?", id, user).Error; err != nil {
			return storage.Missing(err)
		}
		target := messageID
		if target == 0 {
			var err error
			target, err = chatstore.LatestMessageID(tx, id)
			if err != nil {
				return err
			}
		} else if _, err := chatstore.MessageFor(tx, id, target); err != nil {
			return err
		}
		lastRead = p.LastReadMessageID
		if target <= p.LastReadMessageID {
			return nil
		}
		now := shared.Now()
		if err := tx.Model(&domain.ChatParticipant{}).Where("conversation_id = ? AND user_id = ?", id, user).
			Updates(map[string]any{"last_read_message_id": target, "last_read_at": now}).Error; err != nil {
			return err
		}
		lastRead = target
		changed = true
		return nil
	})
	if err == nil && changed && lastRead > 0 && s.Realtime != nil {
		s.Realtime.ConversationRead(peer, id, user, lastRead)
	}
	return err
}

// Unread returns the badge count for the message tab.
func (s *Service) Unread(ctx context.Context, user shared.ID) (UnreadView, error) {
	if user == 0 {
		return UnreadView{}, shared.ErrMissing
	}
	messages, conversations, err := chatstore.Unread(s.DB.WithContext(ctx), user)
	return UnreadView{Messages: messages, Conversations: conversations}, err
}
