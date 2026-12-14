package game

import (
	"crypto/rand"
	"math/big"
)

const (
	SlotSkin  = "skin"
	SlotTheme = "theme"
	SlotTitle = "title"

	ChestPrice  = 100
	WelcomeGems = 100
)

type Rarity string

const (
	Common    Rarity = "common"
	Rare      Rarity = "rare"
	Epic      Rarity = "epic"
	Legendary Rarity = "legendary"
)

var (
	rarityWeights = []struct {
		r Rarity
		w int64
	}{{Common, 60}, {Rare, 28}, {Epic, 10}, {Legendary, 2}}
	DuplicateRefund = map[Rarity]int64{Common: 20, Rare: 40, Epic: 80, Legendary: 250}
)

type Item struct {
	ID      string `json:"id"`
	Slot    string `json:"slot"`
	Name    string `json:"name"`
	Rarity  Rarity `json:"rarity"`
	Default bool   `json:"default,omitempty"`
}

var Catalog = []Item{
	{ID: "skin_novice", Slot: SlotSkin, Name: "Новичок", Rarity: Common, Default: true},
	{ID: "skin_knight", Slot: SlotSkin, Name: "Рыцарь", Rarity: Common},
	{ID: "skin_ranger", Slot: SlotSkin, Name: "Следопыт", Rarity: Common},
	{ID: "skin_merchant", Slot: SlotSkin, Name: "Купец", Rarity: Common},
	{ID: "skin_mage", Slot: SlotSkin, Name: "Маг", Rarity: Rare},
	{ID: "skin_rogue", Slot: SlotSkin, Name: "Плут", Rarity: Rare},
	{ID: "skin_viking", Slot: SlotSkin, Name: "Викинг", Rarity: Rare},
	{ID: "skin_paladin", Slot: SlotSkin, Name: "Паладин", Rarity: Epic},
	{ID: "skin_necro", Slot: SlotSkin, Name: "Некромант", Rarity: Epic},
	{ID: "skin_dragon", Slot: SlotSkin, Name: "Драконоборец", Rarity: Legendary},
	{ID: "skin_king", Slot: SlotSkin, Name: "Золотой король", Rarity: Legendary},

	{ID: "theme_dungeon", Slot: SlotTheme, Name: "Подземелье", Rarity: Common, Default: true},
	{ID: "theme_forest", Slot: SlotTheme, Name: "Тёмный лес", Rarity: Common},
	{ID: "theme_ocean", Slot: SlotTheme, Name: "Морские глубины", Rarity: Common},
	{ID: "theme_desert", Slot: SlotTheme, Name: "Пустыня", Rarity: Rare},
	{ID: "theme_volcano", Slot: SlotTheme, Name: "Вулкан", Rarity: Rare},
	{ID: "theme_space", Slot: SlotTheme, Name: "Космос", Rarity: Epic},
	{ID: "theme_royal", Slot: SlotTheme, Name: "Королевская казна", Rarity: Legendary},

	{ID: "title_novice", Slot: SlotTitle, Name: "Новичок", Rarity: Common, Default: true},
	{ID: "title_counter", Slot: SlotTitle, Name: "Счетовод", Rarity: Common},
	{ID: "title_saver", Slot: SlotTitle, Name: "Бережливый", Rarity: Common},
	{ID: "title_planner", Slot: SlotTitle, Name: "Стратег бюджета", Rarity: Common},
	{ID: "title_keeper", Slot: SlotTitle, Name: "Хранитель сундуков", Rarity: Rare},
	{ID: "title_envelope", Slot: SlotTitle, Name: "Повелитель конвертов", Rarity: Rare},
	{ID: "title_treasurer", Slot: SlotTitle, Name: "Казначей", Rarity: Epic},
	{ID: "title_alchemist", Slot: SlotTitle, Name: "Алхимик процентов", Rarity: Epic},
	{ID: "title_dragon", Slot: SlotTitle, Name: "Дракон на золоте", Rarity: Legendary},
}

func DropChances() map[string]int64 {
	var total int64
	for _, rw := range rarityWeights {
		total += rw.w
	}
	out := map[string]int64{}
	for _, rw := range rarityWeights {
		out[string(rw.r)] = rw.w * 100 / total
	}
	return out
}

func ItemByID(id string) (Item, bool) {
	for _, it := range Catalog {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func DefaultFor(slot string) string {
	for _, it := range Catalog {
		if it.Slot == slot && it.Default {
			return it.ID
		}
	}
	return ""
}

func randN(n int64) int64 {
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		panic(err)
	}
	return v.Int64()
}

func Roll() Item {
	var total int64
	for _, rw := range rarityWeights {
		total += rw.w
	}
	pick := randN(total)
	rarity := Common
	for _, rw := range rarityWeights {
		if pick < rw.w {
			rarity = rw.r
			break
		}
		pick -= rw.w
	}
	var pool []Item
	for _, it := range Catalog {
		if !it.Default && it.Rarity == rarity {
			pool = append(pool, it)
		}
	}
	return pool[randN(int64(len(pool)))]
}

type Goal struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Desc   string `json:"desc"`
	Icon   string `json:"icon"`
	Reward int64  `json:"reward"`
	Target int64  `json:"target"`
}

var Achievements = []Goal{
	{ID: "first_income", Name: "Первая зарплата", Desc: "Добавьте первый доход", Icon: "coins", Reward: 50, Target: 1},
	{ID: "full_distribution", Name: "Всё по полочкам", Desc: "Распределите зарплату до нуля", Icon: "bulletlist", Reward: 100, Target: 1},
	{ID: "envelopes_closed", Name: "Конверты закрыты", Desc: "Отметьте потраченными все расходы одной зарплаты", Icon: "invoice", Reward: 100, Target: 1},
	{ID: "first_saving", Name: "Первый сундук", Desc: "Пополните долгосрочные накопления", Icon: "archive", Reward: 50, Target: 1},
	{ID: "first_template", Name: "Мастер шаблонов", Desc: "Создайте шаблон распределения", Icon: "copy", Reward: 50, Target: 1},
	{ID: "rate_20", Name: "Бережливый", Desc: "Отложите в накопления 20% зарплаты", Icon: "trending-up", Reward: 150, Target: 1},
	{ID: "rate_30", Name: "Железная воля", Desc: "Отложите в накопления 30% зарплаты", Icon: "shield", Reward: 300, Target: 1},
	{ID: "streak_3", Name: "Три зарплаты подряд", Desc: "Откладывайте в накопления с трёх зарплат подряд", Icon: "fire", Reward: 200, Target: 3},
	{ID: "streak_6", Name: "Полгода дисциплины", Desc: "Откладывайте в накопления с шести зарплат подряд", Icon: "crown", Reward: 500, Target: 6},
	{ID: "reserve_done", Name: "Подготовился заранее", Desc: "Накопите резерв и потратьте его по плану", Icon: "gift", Reward: 150, Target: 1},
	{ID: "goal_reached", Name: "Цель достигнута", Desc: "Соберите целевую сумму долгосрочной цели", Icon: "trophy", Reward: 400, Target: 1},
	{ID: "categories_8", Name: "Систематизатор", Desc: "Расходы в 8 разных категориях", Icon: "list-box", Reward: 100, Target: 8},
	{ID: "incomes_12", Name: "Год под контролем", Desc: "Учтите 12 зарплат", Icon: "calendar", Reward: 400, Target: 12},
	{ID: "level_5", Name: "Ученик казначея", Desc: "Достигните 5-го уровня", Icon: "star", Reward: 150, Target: 5},
	{ID: "level_10", Name: "Опытный казначей", Desc: "Достигните 10-го уровня", Icon: "sparkles", Reward: 400, Target: 10},
	{ID: "level_20", Name: "Легенда накоплений", Desc: "Достигните 20-го уровня", Icon: "diamond-gem", Reward: 1000, Target: 20},
	{ID: "ai_chat", Name: "Советник", Desc: "Поговорите с ИИ-помощником", Icon: "lightbulb", Reward: 50, Target: 1},
	{ID: "chests_10", Name: "Охотник за сокровищами", Desc: "Откройте 10 сундуков", Icon: "castle", Reward: 200, Target: 10},
	{ID: "collector_10", Name: "Коллекционер", Desc: "Соберите 10 предметов", Icon: "sword", Reward: 300, Target: 10},
}

var Quests = []Goal{
	{ID: "q_distribute", Name: "Ни рубля без дела", Desc: "Распределите все зарплаты этого месяца до нуля", Icon: "bulletlist", Reward: 60},
	{ID: "q_items", Name: "Летописец", Desc: "Распишите 5 статей в зарплатах этого месяца", Icon: "script", Reward: 40, Target: 5},
	{ID: "q_envelopes", Name: "Закрыть конверты", Desc: "Отметьте потраченными все расходы месяца", Icon: "invoice", Reward: 80},
	{ID: "q_save15", Name: "Десятина в сундук", Desc: "Отложите в накопления 15% дохода месяца", Icon: "archive", Reward: 100, Target: 15},
	{ID: "q_reserve", Name: "Запас на будущее", Desc: "Пополните резерв под скорую трату", Icon: "hourglass", Reward: 40, Target: 1},
}
