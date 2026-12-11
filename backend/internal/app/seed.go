package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Dominga/cards/internal/auth"
	"github.com/Dominga/cards/internal/config"
	"github.com/Dominga/cards/internal/store"
)

// DevAdmin is the administrator seeded in development mode.
var DevAdmin = struct {
	Username    string
	Password    string
	DisplayName string
}{
	Username:    "admin@cards.local",
	Password:    "Changeme123!",
	DisplayName: "Admin",
}

// prepareFirstRun makes sure the first-run token exists while no admin does,
// logs how to use it and removes it once an admin exists.
func prepareFirstRun(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	required, err := st.SetupRequired(ctx)
	if err != nil {
		return err
	}
	if !required {
		return st.ClearSetupToken(ctx)
	}
	token, err := st.EnsureSetupToken(ctx, cfg.SetupToken)
	if err != nil {
		return err
	}

	where := "the app"
	if cfg.PublicURL != "" {
		where = cfg.PublicURL + "/setup"
	}
	log.Warn("no admin yet: create the first one with this one-time setup token",
		"url", where, "token", token)
	return nil
}

// sample is a demo board, with its lists, the cards of each list and the
// labels, and the demo events of the calendar.
type sample struct {
	board       string
	description string
	labels      [][2]string
	lists       []sampleList
	events      []sampleEvent
}

type sampleEvent struct {
	title    string
	notes    string
	location string
	// inDays is the day of the event counted from today, days how long it lasts.
	inDays int
	days   int
	// at is the time it starts, HH:MM; an event without it lasts the whole day.
	at       string
	duration int
	color    string
	// reminder is how many minutes before it rings; 0 for none.
	reminder int
	private  bool
}

type sampleList struct {
	name  string
	cards []sampleCard
}

type sampleCard struct {
	title       string
	description string
	// labels point into the labels of the board.
	labels  []int
	private bool
	// dated cards are due in so many days (negative: overdue), at a time or not.
	dated  bool
	inDays int
	at     string
	// repeat is the rule a dated card comes back by.
	repeat    string
	checklist []string
	done      bool
}

// samples are the demo boards of development mode, by interface language: the
// board and the events of the calendar. Every sample must have the same
// structure in both languages, and the days are counted from today so that the
// demo calendar is never empty.
var samples = map[string]sample{
	"ru": {
		board:       "Семья",
		description: "Общая доска: покупки, дом и дела.",
		labels:      [][2]string{{"Срочно", "#e03131"}, {"Деньги", "#2f9e44"}, {"Машина", "#1971c2"}, {"Дом", "#f08c00"}},
		lists: []sampleList{
			{name: "Покупки", cards: []sampleCard{
				{title: "Продукты на неделю", dated: true, inDays: 1, at: "18:00",
					checklist: []string{"Овощи и фрукты", "Молочное", "Крупы", "Что-нибудь к чаю"}},
				{title: "Зимние шины", labels: []int{2}, dated: true, inDays: 5, description: "Переобуться до первого снега."},
				{title: "Подарок маме", private: true, dated: true, inDays: 12, description: "Выбрать вместе с папой, не показывая маме."},
			}},
			{name: "Дом", cards: []sampleCard{
				{title: "Вызвать сантехника", labels: []int{0, 3}, dated: true, inDays: 0, description: "Капает кран на кухне."},
				{title: "Вернуть книги в библиотеку", labels: []int{3}, dated: true, inDays: -2},
				{title: "Поменять фильтр воды", labels: []int{3}, dated: true, inDays: 9, repeat: "FREQ=MONTHLY;INTERVAL=3"},
				{title: "Полить цветы", labels: []int{3}, dated: true, inDays: 0, repeat: "FREQ=WEEKLY"},
				{title: "Повесить полки", labels: []int{3}, done: true, checklist: []string{"Купить дюбели", "Найти уровень"}},
			}},
			{name: "Дела", cards: []sampleCard{
				{title: "Оплатить коммунальные счета", labels: []int{1}, dated: true, inDays: 2, repeat: "FREQ=MONTHLY"},
				{title: "Записаться к стоматологу", dated: true, inDays: 7, at: "10:30"},
				{title: "Продлить страховку на машину", labels: []int{1, 2}, dated: true, inDays: 20},
			}},
		},
		events: []sampleEvent{
			{title: "День рождения бабушки", inDays: 3, days: 1, color: "#be4bdb", notes: "Позвонить утром и спеть."},
			{title: "Кино всей семьёй", inDays: 2, at: "19:00", duration: 120, color: "#2f9e44",
				location: "Кинотеатр в торговом центре", reminder: 60},
			{title: "Школьный спектакль", inDays: 6, at: "17:00", duration: 90, color: "#f08c00",
				location: "Школа, актовый зал", notes: "Прийти пораньше: места не пронумерованы.", reminder: 1440},
			{title: "Отпуск", inDays: 14, days: 7, color: "#1971c2"},
			{title: "Свидание", inDays: 4, at: "20:00", duration: 120, color: "#e03131", private: true,
				location: "Ресторан на набережной", reminder: 30},
		},
	},
	"en": {
		board:       "Family",
		description: "One board for everybody: shopping, home and errands.",
		labels:      [][2]string{{"Urgent", "#e03131"}, {"Money", "#2f9e44"}, {"Car", "#1971c2"}, {"Home", "#f08c00"}},
		lists: []sampleList{
			{name: "Shopping", cards: []sampleCard{
				{title: "Groceries for the week", dated: true, inDays: 1, at: "18:00",
					checklist: []string{"Vegetables and fruit", "Dairy", "Grains", "Something for tea"}},
				{title: "Winter tires", labels: []int{2}, dated: true, inDays: 5, description: "Change them before the first snow."},
				{title: "Present for mom", private: true, dated: true, inDays: 12, description: "Pick it with dad, without showing mom."},
			}},
			{name: "Home", cards: []sampleCard{
				{title: "Call the plumber", labels: []int{0, 3}, dated: true, inDays: 0, description: "The kitchen tap is dripping."},
				{title: "Return the books to the library", labels: []int{3}, dated: true, inDays: -2},
				{title: "Change the water filter", labels: []int{3}, dated: true, inDays: 9, repeat: "FREQ=MONTHLY;INTERVAL=3"},
				{title: "Water the plants", labels: []int{3}, dated: true, inDays: 0, repeat: "FREQ=WEEKLY"},
				{title: "Put up the shelves", labels: []int{3}, done: true, checklist: []string{"Buy wall plugs", "Find the level"}},
			}},
			{name: "Errands", cards: []sampleCard{
				{title: "Pay the utility bills", labels: []int{1}, dated: true, inDays: 2, repeat: "FREQ=MONTHLY"},
				{title: "Book the dentist", dated: true, inDays: 7, at: "10:30"},
				{title: "Renew the car insurance", labels: []int{1, 2}, dated: true, inDays: 20},
			}},
		},
		events: []sampleEvent{
			{title: "Grandma's birthday", inDays: 3, days: 1, color: "#be4bdb", notes: "Call in the morning and sing."},
			{title: "Family night at the movies", inDays: 2, at: "19:00", duration: 120, color: "#2f9e44",
				location: "The cinema at the mall", reminder: 60},
			{title: "School play", inDays: 6, at: "17:00", duration: 90, color: "#f08c00",
				location: "School auditorium", notes: "Come early: the seats are not numbered.", reminder: 1440},
			{title: "Vacation", inDays: 14, days: 7, color: "#1971c2"},
			{title: "Date night", inDays: 4, at: "20:00", duration: 120, color: "#e03131", private: true,
				location: "The restaurant on the embankment", reminder: 30},
		},
	},
}

// seedDevelopment fills an empty database in development mode with a dev
// admin and a demo board in the language cfg names. It never runs in production.
func seedDevelopment(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	users, err := st.Users(ctx)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return nil
	}
	hash, err := auth.HashPassword(DevAdmin.Password)
	if err != nil {
		return err
	}
	admin := &store.User{
		Username:       DevAdmin.Username,
		DisplayName:    DevAdmin.DisplayName,
		IsAdmin:        true,
		Locale:         store.DefaultLocale,
		RemindersScope: store.ScopeAll,
	}
	if err := st.CreateUser(ctx, admin, hash); err != nil {
		return err
	}
	log.Warn("development mode: created the dev admin", "username", DevAdmin.Username, "password", DevAdmin.Password)

	demo, ok := samples[cfg.SeedLang]
	if !ok {
		demo = samples[store.DefaultLocale]
	}
	if err := seedSample(ctx, st, admin, demo); err != nil {
		return err
	}
	log.Info("development mode: created the sample board", "name", demo.board)
	return nil
}

// seedSample stores a demo board with everything on it and the demo events.
// owner is the creator and the only member of what is private.
func seedSample(ctx context.Context, st *store.Store, owner *store.User, demo sample) error {
	board := &store.Board{Name: demo.board, Description: demo.description, Visibility: store.VisibilityAll, CreatedBy: owner.ID}
	if err := st.CreateBoard(ctx, board, nil); err != nil {
		return err
	}
	labels := make([]int64, len(demo.labels))
	for i, l := range demo.labels {
		label := &store.Label{BoardID: board.ID, Name: l[0], Color: l[1]}
		if err := st.CreateLabel(ctx, label); err != nil {
			return err
		}
		labels[i] = label.ID
	}

	// A completed card has its whole checklist ticked.
	ticked := true
	for _, list := range demo.lists {
		column := &store.List{BoardID: board.ID, Name: list.name}
		if err := st.CreateList(ctx, column); err != nil {
			return err
		}
		for _, sc := range list.cards {
			card := &store.Card{
				BoardID:     board.ID,
				ListID:      column.ID,
				Title:       sc.title,
				Description: sc.description,
				Visibility:  store.VisibilityAll,
				DueDate:     dueDate(sc.dated, sc.inDays),
				DueTime:     sc.at,
				Recurrence:  sc.repeat,
				CreatedBy:   owner.ID,
			}
			var members []int64
			if sc.private {
				card.Visibility = store.VisibilityMembers
				members = []int64{owner.ID}
			}
			var own []int64
			for _, i := range sc.labels {
				own = append(own, labels[i])
			}
			if err := st.CreateCard(ctx, card, own, members); err != nil {
				return err
			}
			for _, text := range sc.checklist {
				item, err := st.AddChecklistItem(ctx, card.ID, text)
				if err != nil {
					return err
				}
				if sc.done {
					if _, err := st.UpdateChecklistItem(ctx, item.ID, nil, &ticked); err != nil {
						return err
					}
				}
			}
			if sc.done {
				if _, err := st.SetCardDone(ctx, card.ID, true, owner.ID); err != nil {
					return err
				}
			}
		}
	}

	for _, se := range demo.events {
		event := &store.Event{
			Title:      se.title,
			Notes:      se.notes,
			Location:   se.location,
			AllDay:     se.at == "",
			Color:      se.color,
			Visibility: store.VisibilityAll,
			CreatedBy:  owner.ID,
		}
		var members []int64
		if se.private {
			event.Visibility = store.VisibilityMembers
			members = []int64{owner.ID}
		}
		// An all-day event keeps its days; one with a time is kept as an instant.
		day := time.Now().AddDate(0, 0, se.inDays)
		if se.at == "" {
			event.StartAt = day.Format("2006-01-02")
			event.EndAt = day.AddDate(0, 0, se.days-1).Format("2006-01-02")
		} else {
			clock, err := time.Parse("15:04", se.at)
			if err != nil {
				return fmt.Errorf("sample event %q: %w", se.title, err)
			}
			from := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, time.Local)
			event.StartAt = store.FormatTime(from)
			event.EndAt = store.FormatTime(from.Add(time.Duration(se.duration) * time.Minute))
			if se.reminder > 0 {
				reminder := se.reminder
				event.ReminderMinutes = &reminder
			}
		}
		if err := st.CreateEvent(ctx, event, members); err != nil {
			return err
		}
	}
	return nil
}

// dueDate is the date in so many days; empty for a card without a date.
func dueDate(dated bool, inDays int) string {
	if !dated {
		return ""
	}
	return time.Now().AddDate(0, 0, inDays).Format("2006-01-02")
}
