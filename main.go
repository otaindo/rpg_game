package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

// ==================== СЮЖЕТ И ЛОР ИГРЫ ====================
type StoryChapter int

const (
	ChapterPrologue StoryChapter = iota
	ChapterDarkRising
	ChapterBetrayal
	ChapterFinalStand
)

var gameStory = map[StoryChapter]struct {
	Title       string
	Description string
	Enemies     []string
	BossQuote   string
	VictoryText string
	DefeatText  string
}{
	ChapterPrologue: {
		Title:       "Пробуждение Героя",
		Description: "Древнее пророчество гласило: когда тень покроет королевство Элдория, из пепла восстанет избранный воин. Вы — последний наследник ордена Серебряного Клинка. Ваша миссия: остановить тёмного лорда Малгора, чьи армии уже маршируют к столице.",
		Enemies:     []string{"Тёмный рыцарь", "Падший паладин", "Теневой ассасин"},
		BossQuote:   "Ты всего лишь песчинка в песочных часах судьбы, герой. Твоё время истекло!",
		VictoryText: "Вы победили первого слугу тьмы! Но это лишь начало пути. Где-то в замке Малгор готовит свой следующий ход...",
		DefeatText:  "Тьма поглотила вас... Но пророчество ещё не исполнено. Возможно, в другой реальности вы станете тем, кто спасёт Элдорью.",
	},
	ChapterDarkRising: {
		Title:       "Восход Тьмы",
		Description: "Армии Малгора захватили восточные земли. Вы должны пробиться через его легионы, собрать древние артефакты и найти союзников среди свободных народов. Время работает против вас.",
		Enemies:     []string{"Демонический страж", "Некромант", "Осквернённый дракон"},
		BossQuote:   "Твоё сопротивление лишь отсрочит неизбежное. Элдория уже мертва в моих глазах!",
		VictoryText: "Вы остановили вторжение! Но Малгор отступил в свой чёрный замок. Финальная битва ещё впереди...",
		DefeatText:  "Ваши усилия были тщетны. Королевство пало. Но легенды о вашем подвиге будут жить вечно...",
	},
	ChapterBetrayal: {
		Title:       "Предательство",
		Description: "Среди ваших союзников оказался предатель. Доверие — теперь роскошь. Вы должны сражаться не только с врагами, но и раскрыть заговор, прежде чем он уничтожит всё, за что вы боролись.",
		Enemies:     []string{"Двойник", "Теневой маг", "Предатель-рыцарь"},
		BossQuote:   "Ты доверял не тем, герой. Теперь ты умрёшь в одиночестве, как и все, кто верил в свет!",
		VictoryText: "Заговор раскрыт! Но цена победы высока. Сможете ли вы простить тех, кто обманул вас ради 'большего блага'?",
		DefeatText:  "Предательство оказалось сильнее вашей воли. История запомнит вас как героя, павшего от руки того, кого считал братом...",
	},
	ChapterFinalStand: {
		Title:       "Последний Рубеж",
		Description: "Врата чёрного замка открыты. Малгор ждёт вас в тронном зале, окружённый тёмной магией. Это ваш последний бой. Судьба всего королевства зависит от вашего клинка.",
		Enemies:     []string{"Тень Малгора", "Демон Бездны", "Лорд Малгор"},
		BossQuote:   "Добро пожаловать в твой кошмар, избранный. Здесь заканчивается твоя легенда и начинается моя вечность!",
		VictoryText: "🏆 ВЫ ПОБЕДИЛИ! 🏆\nТьма рассеялась. Элдория свободна. Ваше имя будет воспеваться в песнях тысячелетиями. Герой, вы исполнили пророчество.",
		DefeatText:  "💀 ТЬМА ПОБЕДИЛА 💀\nНо даже в самой глубокой ночи остаётся искра надежды. Кто-то другой возьмёт ваш клинок и продолжит борьбу...",
	},
}

// ==================== КОНФИГУРАЦИЯ ИГРЫ ====================
const (
	START_HP          = 100
	START_MANA        = 50
	START_GOLD        = 100
	MANA_REGEN        = 10
	HEAL_BETWEEN_BOSS = 30
	SERVER_PORT       = "8080"
	WS_PATH           = "/ws"
	CRITICAL_CHANCE   = 15
	PARRY_CHANCE      = 20
)

type BodyPart int

const (
	Head BodyPart = iota
	Torso
	Arms
	Legs
)

func (bp BodyPart) String() string {
	return []string{"голова", "торс", "руки", "ноги"}[bp]
}

type ItemType int

const (
	Weapon ItemType = iota
	Armor
	Consumable
	Special
)

type AbilityType int

const (
	DamageAbility AbilityType = iota
	HealAbility
	BuffAbility
	DebuffAbility
)

type EffectType int

const (
	EffectDamageOverTime EffectType = iota
	EffectHealOverTime
	EffectBuffAttack
	EffectBuffDefense
	EffectDebuffAttack
	EffectDebuffDefense
	EffectStun
)

type Effect struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Type        EffectType `json:"type"`
	Duration    int        `json:"duration"`
	Value       int        `json:"value"`
	ApplyOnTurn bool       `json:"apply_on_turn"`
	SourceName  string     `json:"source_name"`
	Target      *Character `json:"-"`
}

// ==================== СЕТЕВЫЕ ТИПЫ ====================
type MessageType int

const (
	MsgJoin MessageType = iota
	MsgAction
	MsgChat
	MsgLeave
	MsgGameState
	MsgGameOver
	MsgError
	MsgInventoryCommand
	MsgStoryUpdate
)

type GameMessage struct {
	Type     MessageType `json:"type"`
	PlayerID int         `json:"player_id,omitempty"`
	Data     interface{} `json:"data,omitempty"`
}

type JoinData struct {
	Name string `json:"name"`
}

type ActionData struct {
	ActionType string   `json:"action_type"`
	HitPart    BodyPart `json:"hit_part,omitempty"`
	BlockPart  BodyPart `json:"block_part"`
	AbilityID  int      `json:"ability_id,omitempty"`
}

type ChatData struct {
	Text string `json:"text"`
}

type GameStateData struct {
	Players      []*PlayerState `json:"players"`
	TurnIndex    int            `json:"turn_index"`
	Round        int            `json:"round"`
	StoryChapter StoryChapter   `json:"story_chapter,omitempty"`
	StoryText    string         `json:"story_text,omitempty"`
}

type PlayerState struct {
	Name         string    `json:"name"`
	HP           int       `json:"hp"`
	MaxHP        int       `json:"max_hp"`
	Mana         int       `json:"mana"`
	MaxMana      int       `json:"max_mana"`
	Strength     int       `json:"strength"`
	Gold         int       `json:"gold"`
	Inventory    []Item    `json:"inventory"`
	Equipment    []Item    `json:"equipment"`
	Abilities    []Ability `json:"abilities"`
	Effects      []Effect  `json:"effects"`
	StoryProgress StoryChapter `json:"story_progress,omitempty"`
}

type GameOverData struct {
	WinnerName string `json:"winner_name"`
	StoryEnding string `json:"story_ending,omitempty"`
}

type ErrorData struct {
	Message string `json:"message"`
}

type InventoryCommandData struct {
	Command   string `json:"command"`
	ItemIndex int    `json:"item_index,omitempty"`
}

type StoryUpdateData struct {
	Chapter StoryChapter `json:"chapter"`
	Text    string       `json:"text"`
	Title   string       `json:"title"`
}

// ==================== СТРУКТУРЫ ДАННЫХ ====================
type Ability struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Type        AbilityType `json:"type"`
	Damage      int         `json:"damage"`
	Heal        int         `json:"heal"`
	ManaCost    int         `json:"mana_cost"`
	BuffAttack  int         `json:"buff_attack"`
	BuffDefense int         `json:"buff_defense"`
	Effect      *Effect     `json:"-"`
}

type Item struct {
	Name         string   `json:"name"`
	Type         ItemType `json:"type"`
	Attack       int      `json:"attack"`
	Defence      int      `json:"defence"`
	PlusHP       int      `json:"plus_hp"`
	PlusMana     int      `json:"plus_mana"`
	Price        int      `json:"price"`
	EffectOnHit  *Effect  `json:"-"`
	EffectChance int      `json:"-"`
	Lore         string   `json:"lore,omitempty"`
}

type Character interface {
	GetName() string
	GetHP() int
	GetMana() int
	GetStrength() int
	SetHP(int)
	SetMana(int)
	Hit() BodyPart
	Block() BodyPart
	IsAlive() bool
	UseAbility(ability Ability, target Character) string
	AddEffect(effect Effect)
	ApplyEffects()
	ClearExpiredEffects()
	GetDefense() int
}

type Player struct {
	Name          string
	HP            int
	MaxHP         int
	Mana          int
	MaxMana       int
	Strength      int
	BaseStrength  int
	Gold          int
	Inventory     []Item
	Equipment     []Item
	Abilities     []Ability
	ActiveBuffs   struct {
		AttackBuff  int
		DefenseBuff int
	}
	Effects       []Effect
	StoryProgress StoryChapter
	Quests        []string
	Reputation    map[string]int
}

type Enemy struct {
	Name       string
	HP         int
	Mana       int
	Strength   int
	Loot       []Item
	GoldDrop   int
	Ability    Ability
	DeathQuote string
	Effects    []Effect
	StoryRole  string
	Chapter    StoryChapter
}

type Merchant struct {
	Name     string
	Items    []Item
	Dialogue string
	StoryHint string
}

// ==================== РЕАЛИЗАЦИЯ МЕТОДОВ ====================
func (p *Player) GetName() string                              { return p.Name }
func (p *Player) GetHP() int                                   { return p.HP }
func (p *Player) GetMana() int                                 { return p.Mana }
func (p *Player) GetDefense() int                              { return 0 }
func (p *Player) IsAlive() bool                                { return p.HP > 0 }

func (p *Player) GetStrength() int {
	totalStrength := p.BaseStrength + p.ActiveBuffs.AttackBuff
	for _, item := range p.Equipment {
		if item.Type == Weapon {
			totalStrength += item.Attack
		}
	}
	for _, e := range p.Effects {
		if e.Type == EffectBuffAttack {
			totalStrength += e.Value
		}
		if e.Type == EffectDebuffAttack {
			totalStrength -= e.Value
		}
	}
	return totalStrength
}

func (p *Player) SetHP(hp int) {
	p.HP = hp
	if p.HP > p.MaxHP {
		p.HP = p.MaxHP
	}
	if p.HP < 0 {
		p.HP = 0
	}
}

func (p *Player) SetMana(mana int) {
	p.Mana = mana
	if p.Mana > p.MaxMana {
		p.Mana = p.MaxMana
	}
	if p.Mana < 0 {
		p.Mana = 0
	}
}

func (p *Player) Hit() BodyPart {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("\nВыберите часть тела для удара:")
	fmt.Println("0 - голова, 1 - торс, 2 - руки, 3 - ноги")
	for {
		fmt.Print("Ваш выбор: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		choice, err := strconv.Atoi(input)
		if err == nil && choice >= 0 && choice <= 3 {
			return BodyPart(choice)
		}
		fmt.Println("Неверный выбор! Введите число от 0 до 3")
	}
}

func (p *Player) Block() BodyPart {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("\nВыберите часть тела для защиты:")
	fmt.Println("0 - голова, 1 - торс, 2 - руки, 3 - ноги")
	for {
		fmt.Print("Ваш выбор: ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		choice, err := strconv.Atoi(input)
		if err == nil && choice >= 0 && choice <= 3 {
			return BodyPart(choice)
		}
		fmt.Println("Неверный выбор! Введите число от 0 до 3")
	}
}

func (p *Player) AddEffect(effect Effect) {
	for i, e := range p.Effects {
		if e.Name == effect.Name {
			if effect.Duration > p.Effects[i].Duration {
				p.Effects[i].Duration = effect.Duration
			}
			return
		}
	}
	p.Effects = append(p.Effects, effect)
}

func (p *Player) ApplyEffects() {
	for _, e := range p.Effects {
		if e.ApplyOnTurn {
			switch e.Type {
			case EffectDamageOverTime:
				damage := e.Value
				p.SetHP(p.HP - damage)
				fmt.Printf("%s получает %d урона от %s!\n", p.Name, damage, e.Name)
			case EffectHealOverTime:
				heal := e.Value
				p.SetHP(p.HP + heal)
				fmt.Printf("%s восстанавливает %d HP от %s!\n", p.Name, heal, e.Name)
			}
		}
	}
}

func (p *Player) ClearExpiredEffects() {
	newEffects := make([]Effect, 0)
	for _, e := range p.Effects {
		if e.Duration > 0 {
			e.Duration--
			newEffects = append(newEffects, e)
		} else {
			fmt.Printf("%s: эффект '%s' закончился.\n", p.Name, e.Name)
		}
	}
	p.Effects = newEffects
}

func (p *Player) UseAbility(ability Ability, target Character) string {
	if p.Mana < ability.ManaCost {
		return "Недостаточно маны!"
	}
	p.Mana -= ability.ManaCost
	result := ""
	switch ability.Type {
	case DamageAbility:
		damage := ability.Damage + p.GetStrength()/2
		if rand.Intn(100) < CRITICAL_CHANCE {
			damage = damage * 2
			result += "КРИТИЧЕСКИЙ УДАР! "
		}
		target.SetHP(target.GetHP() - damage)
		result += fmt.Sprintf("%s использует %s и наносит %d урона!", p.Name, ability.Name, damage)
	case HealAbility:
		heal := ability.Heal
		p.SetHP(p.HP + heal)
		result = fmt.Sprintf("%s использует %s и восстанавливает %d HP!", p.Name, ability.Name, heal)
	case BuffAbility:
		p.ActiveBuffs.AttackBuff += ability.BuffAttack
		p.ActiveBuffs.DefenseBuff += ability.BuffDefense
		result = fmt.Sprintf("%s использует %s! Атака +%d, Защита +%d", p.Name, ability.Name, ability.BuffAttack, ability.BuffDefense)
	case DebuffAbility:
		if ability.Effect != nil {
			newEffect := *ability.Effect
			newEffect.SourceName = p.Name
			target.AddEffect(newEffect)
			result = fmt.Sprintf("%s использует %s и накладывает '%s' на %s!", p.Name, ability.Name, ability.Effect.Name, target.GetName())
		} else {
			result = fmt.Sprintf("%s использует %s, но ничего не произошло.", p.Name, ability.Name)
		}
	}
	return result
}

// Enemy methods
func (e *Enemy) GetName() string         { return e.Name }
func (e *Enemy) GetHP() int              { return e.HP }
func (e *Enemy) GetMana() int            { return e.Mana }
func (e *Enemy) GetStrength() int        { return e.Strength }
func (e *Enemy) GetDefense() int         { return 0 }
func (e *Enemy) SetHP(hp int)            { e.HP = hp; if e.HP < 0 { e.HP = 0 } }
func (e *Enemy) SetMana(mana int)        { e.Mana = mana; if e.Mana < 0 { e.Mana = 0 } }
func (e *Enemy) Hit() BodyPart           { return BodyPart(rand.Intn(4)) }
func (e *Enemy) Block() BodyPart         { return BodyPart(rand.Intn(4)) }
func (e *Enemy) IsAlive() bool           { return e.HP > 0 }
func (e *Enemy) AddEffect(effect Effect) { e.Effects = append(e.Effects, effect) }
func (e *Enemy) ApplyEffects()           {}
func (e *Enemy) ClearExpiredEffects()    {}
func (e *Enemy) UseAbility(ability Ability, target Character) string {
	if e.Mana < ability.ManaCost {
		return "У противника недостаточно маны!"
	}
	e.Mana -= ability.ManaCost
	result := ""
	switch ability.Type {
	case DamageAbility:
		damage := ability.Damage + e.Strength/2
		target.SetHP(target.GetHP() - damage)
		result = fmt.Sprintf("%s использует %s и наносит %d урона!", e.Name, ability.Name, damage)
	case HealAbility:
		heal := ability.Heal
		e.SetHP(e.HP + heal)
		result = fmt.Sprintf("%s использует %s и восстанавливает %d HP!", e.Name, ability.Name, heal)
	case BuffAbility:
		result = fmt.Sprintf("%s использует %s!", e.Name, ability.Name)
	case DebuffAbility:
		if ability.Effect != nil {
			newEffect := *ability.Effect
			newEffect.SourceName = e.Name
			target.AddEffect(newEffect)
			result = fmt.Sprintf("%s использует %s и накладывает '%s' на %s!", e.Name, ability.Name, ability.Effect.Name, target.GetName())
		} else {
			result = fmt.Sprintf("%s использует %s, но ничего не произошло.", e.Name, ability.Name)
		}
	}
	return result
}

// ==================== ИНВЕНТАРЬ ====================
func (p *Player) TakeOff(i int) {
	if i < 0 || i >= len(p.Equipment) {
		fmt.Println("Неверный индекс предмета!")
		return
	}
	item := p.Equipment[i]
	p.Equipment = append(p.Equipment[:i], p.Equipment[i+1:]...)
	p.Inventory = append(p.Inventory, item)
	fmt.Printf("Вы сняли: %s\n", item.Name)
	if item.Lore != "" {
		fmt.Printf("📜 %s\n", item.Lore)
	}
}

func (p *Player) Equip(i int) {
	if i < 0 || i >= len(p.Inventory) {
		fmt.Println("Неверный индекс предмета!")
		return
	}
	item := p.Inventory[i]
	if item.Type == Consumable {
		p.SetHP(p.HP + item.PlusHP)
		p.SetMana(p.Mana + item.PlusMana)
		p.Inventory = append(p.Inventory[:i], p.Inventory[i+1:]...)
		fmt.Printf("Вы использовали %s!\n", item.Name)
		if item.Lore != "" {
			fmt.Printf("📜 %s\n", item.Lore)
		}
		return
	}
	for _, equipped := range p.Equipment {
		if equipped.Type == item.Type {
			fmt.Printf("У вас уже экипирован предмет типа %s!\n", getItemTypeName(item.Type))
			return
		}
	}
	p.Inventory = append(p.Inventory[:i], p.Inventory[i+1:]...)
	p.Equipment = append(p.Equipment, item)
	fmt.Printf("Вы экипировали: %s\n", item.Name)
	if item.Lore != "" {
		fmt.Printf("📜 %s\n", item.Lore)
	}
}

func (p *Player) UseItem(i int) {
	if i < 0 || i >= len(p.Inventory) {
		fmt.Println("Неверный индекс предмета!")
		return
	}
	item := p.Inventory[i]
	if item.Type == Consumable {
		p.SetHP(p.HP + item.PlusHP)
		p.SetMana(p.Mana + item.PlusMana)
		p.Inventory = append(p.Inventory[:i], p.Inventory[i+1:]...)
		fmt.Printf("Вы использовали %s!\n", item.Name)
		if item.Lore != "" {
			fmt.Printf("📜 %s\n", item.Lore)
		}
	} else {
		fmt.Println("Этот предмет нельзя использовать напрямую.")
	}
}

func (p *Player) ShowInventory() {
	fmt.Println("\n=== ИНВЕНТАРЬ ===")
	fmt.Printf("Золото: %d\n", p.Gold)
	if len(p.Inventory) == 0 {
		fmt.Println("Инвентарь пуст")
		return
	}
	for i, item := range p.Inventory {
		fmt.Printf("%d. %s", i, item.Name)
		switch item.Type {
		case Weapon:
			fmt.Printf(" (Оружие, +%d к атаке)", item.Attack)
		case Armor:
			fmt.Printf(" (Броня, +%d к защите)", item.Defence)
		case Consumable:
			fmt.Printf(" (Расходник, +%d HP, +%d маны)", item.PlusHP, item.PlusMana)
		}
		if item.Lore != "" {
			fmt.Printf("\n   📜 %s", item.Lore)
		}
		fmt.Println()
	}
}

func (p *Player) ShowEquipment() {
	fmt.Println("\n=== ЭКИПИРОВКА ===")
	if len(p.Equipment) == 0 {
		fmt.Println("Нет экипированных предметов")
		return
	}
	for i, item := range p.Equipment {
		fmt.Printf("%d. %s", i, item.Name)
		switch item.Type {
		case Weapon:
			fmt.Printf(" (Оружие, +%d к атаке)", item.Attack)
		case Armor:
			fmt.Printf(" (Броня, +%d к защите)", item.Defence)
		}
		if item.Lore != "" {
			fmt.Printf("\n   📜 %s", item.Lore)
		}
		fmt.Println()
	}
}

func (p *Player) ShowAbilities() {
	fmt.Println("\n=== СПОСОБНОСТИ ===")
	for i, ability := range p.Abilities {
		fmt.Printf("%d. %s - %s (Мана: %d)\n", i, ability.Name, ability.Description, ability.ManaCost)
	}
}

func getItemTypeName(itemType ItemType) string {
	return []string{"Оружие", "Броня", "Расходник", "Особый"}[itemType]
}

// ==================== ПРЕДМЕТЫ И СПОСОБНОСТИ ====================
func createGameItems() []Item {
	poisonEffect := Effect{
		Name:        "Отравление",
		Description: "Яд наносит 5 урона каждый ход",
		Type:        EffectDamageOverTime,
		Duration:    3,
		Value:       5,
		ApplyOnTurn: true,
	}
	
	bleedEffect := Effect{
		Name:        "Кровотечение",
		Description: "Рана кровоточит, нанося 8 урона каждый ход",
		Type:        EffectDamageOverTime,
		Duration:    2,
		Value:       8,
		ApplyOnTurn: true,
	}
	
	return []Item{
		{Name: "Длинный меч", Type: Weapon, Attack: 18, Price: 125, Lore: "Клинок, ковавшийся в кузницах Серебряного Ордена. Легенды гласят, что он помнит прикосновение первого короля Элдории."},
		{Name: "Боевой топор", Type: Weapon, Attack: 23, Price: 177, Lore: "Топор северных варваров. Каждый шрам на его лезвии — история битвы."},
		{Name: "Кольчуга", Type: Armor, Defence: 10, Price: 125, Lore: "Лёгкая, но надёжная защита. Носилась рыцарями-странниками."},
		{Name: "Латный доспех", Type: Armor, Defence: 15, Price: 150, Lore: "Тяжёлые латы, выкованные мастерами Гномьих Гор. Выдерживают удары, от которых ломаются обычные мечи."},
		{Name: "Малое зелье здоровья", Type: Consumable, PlusHP: 20, Price: 20, Lore: "Эликсир, сваренный из лунных трав. Восстанавливает силы в трудный час."},
		{Name: "Большое зелье здоровья", Type: Consumable, PlusHP: 50, Price: 45, Lore: "Редкое зелье, рецепт которого утерян. Говорят, в его составе есть слеза феникса."},
		{Name: "Отравленный кинжал", Type: Weapon, Attack: 15, Price: 150, EffectOnHit: &poisonEffect, EffectChance: 30, Lore: "Клинок ассасинов Теневого Клана. Яд на его лезвии добывается из цветов, растущих только в Долине Смерти."},
		{Name: "Кровавый топор", Type: Weapon, Attack: 28, Price: 220, EffectOnHit: &bleedEffect, EffectChance: 25, Lore: "Проклятое оружие. Чем больше крови оно проливает, тем острее становится его лезвие."},
	}
}

func createAbilities() []Ability {
	poisonEffect := Effect{
		Name:        "Отравление",
		Description: "Яд наносит 5 урона каждый ход в течение 3 ходов",
		Type:        EffectDamageOverTime,
		Duration:    3,
		Value:       5,
		ApplyOnTurn: true,
	}
	
	return []Ability{
		{Name: "Смертельный удар", Description: "Мощный удар, наносящий огромный урон", Type: DamageAbility, Damage: 100, ManaCost: 80},
		{Name: "Быстрый выпад", Description: "Стремительная атака со средним уроном", Type: DamageAbility, Damage: 10, ManaCost: 5},
		{Name: "Боевой дух", Description: "Внутренняя концентрация усиливает атаку и защиту", Type: BuffAbility, BuffAttack: 10, ManaCost: 10},
		{Name: "Молитва", Description: "Обращение к древним богам исцеляет раны", Type: HealAbility, Heal: 25, ManaCost: 15},
		{Name: "Отравленный клинок", Description: "Удар, накладывающий яд на врага", Type: DebuffAbility, Damage: 20, ManaCost: 20, Effect: &poisonEffect},
	}
}

func getStartingInventory() []Item {
	return []Item{
		{Name: "Меч новобранца", Type: Weapon, Attack: 5, Lore: "Ваш первый клинок. Простой, но надёжный. С него начинается путь героя."},
		{Name: "Стёганый доспех", Type: Armor, Defence: 5, Lore: "Лёгкая защита, в которой вы начинали обучение в Ордене."},
		{Name: "Малое зелье здоровья", Type: Consumable, PlusHP: 20, Lore: "Подарок наставника на случай трудной битвы."},
	}
}

// ==================== СЮЖЕТНЫЕ ФУНКЦИИ ====================
func printStoryIntroduction() {
	fmt.Println("\n" + strings.Repeat("═", 60))
	fmt.Println("🗡️  ЭЛДОРИЯ: ХРОНИКИ ИЗБРАННОГО  🗡️")
	fmt.Println(strings.Repeat("═", 60))
	fmt.Println("\n" + gameStory[ChapterPrologue].Description)
	fmt.Println("\n" + strings.Repeat("─", 60))
	fmt.Println("📜 ВАША ИСТОРИЯ НАЧИНАЕТСЯ...")
	fmt.Println(strings.Repeat("─", 60) + "\n")
}

func printChapterIntro(chapter StoryChapter) {
	ch := gameStory[chapter]
	fmt.Println("\n" + strings.Repeat("★", 60))
	fmt.Printf("📖 ГЛАВА %d: %s\n", chapter+1, ch.Title)
	fmt.Println(strings.Repeat("★", 60))
	fmt.Println("\n" + ch.Description)
	fmt.Println("\n⚔️  Предстоящие противники:")
	for _, enemy := range ch.Enemies {
		fmt.Printf("   • %s\n", enemy)
	}
	fmt.Println(strings.Repeat("─", 60) + "\n")
}

func printVictoryStory(chapter StoryChapter) {
	ch := gameStory[chapter]
	fmt.Println("\n" + strings.Repeat("🌟", 30))
	fmt.Println(ch.VictoryText)
	fmt.Println(strings.Repeat("🌟", 30) + "\n")
}

func printDefeatStory(chapter StoryChapter) {
	ch := gameStory[chapter]
	fmt.Println("\n" + strings.Repeat("💀", 30))
	fmt.Println(ch.DefeatText)
	fmt.Println(strings.Repeat("💀", 30) + "\n")
}

func createStoryEnemy(chapter StoryChapter) *Enemy {
	ch := gameStory[chapter]
	enemyName := ch.Enemies[rand.Intn(len(ch.Enemies))]
	
	enemies := map[string]Enemy{
		"Тёмный рыцарь": {
			Name: "Тёмный рыцарь", HP: 80, Mana: 40, Strength: 12,
			DeathQuote: "Малгор... отомсти... за меня...",
			StoryRole: "Первый слуга Тьмы, посланный остановить вас",
			Chapter: ChapterPrologue,
		},
		"Падший паладин": {
			Name: "Падший паладин", HP: 95, Mana: 50, Strength: 14,
			DeathQuote: "Свет... покинул меня... но тьма... тоже не приняла...",
			StoryRole: "Бывший брат по Ордену, соблазнённый обещаниями Малгора",
			Chapter: ChapterPrologue,
		},
		"Теневой ассасин": {
			Name: "Теневой ассасин", HP: 70, Mana: 60, Strength: 16,
			DeathQuote: "Тени... всегда... найдут... тебя...",
			StoryRole: "Убийца из Теневого Клана, нанятый для устранения героя",
			Chapter: ChapterPrologue,
		},
		"Демонический страж": {
			Name: "Демонический страж", HP: 120, Mana: 30, Strength: 18,
			DeathQuote: "Врата Бездны... уже открыты... слишком поздно...",
			StoryRole: "Демон, призванный Малгором для охраны восточных земель",
			Chapter: ChapterDarkRising,
		},
		"Некромант": {
			Name: "Некромант", HP: 60, Mana: 80, Strength: 10,
			DeathQuote: "Смерть... не конец... я вернусь... из праха...",
			StoryRole: "Тёмный маг, воскрешающий павших воинов для армии Малгора",
			Chapter: ChapterDarkRising,
		},
		"Осквернённый дракон": {
			Name: "Осквернённый дракон", HP: 150, Mana: 40, Strength: 22,
			DeathQuote: "Огонь... гаснет... но тьма... вечна...",
			StoryRole: "Древний дракон, чью душу поработила магия Малгора",
			Chapter: ChapterDarkRising,
		},
		"Двойник": {
			Name: "Двойник", HP: 100, Mana: 50, Strength: 10,
			DeathQuote: "Ты так и не понял... кто настоящий враг...",
			StoryRole: "Магическая копия вас, созданная предателем",
			Chapter: ChapterBetrayal,
		},
		"Теневой маг": {
			Name: "Теневой маг", HP: 75, Mana: 90, Strength: 12,
			DeathQuote: "Иллюзии... были моим оружием... а твоя вера... моей жертвой...",
			StoryRole: "Мастер иллюзий, скрывающий истинного предателя",
			Chapter: ChapterBetrayal,
		},
		"Предатель-рыцарь": {
			Name: "Предатель-рыцарь", HP: 110, Mana: 45, Strength: 15,
			DeathQuote: "Я сделал это... ради Элдории... ты поймёшь... когда станет... слишком поздно...",
			StoryRole: "Ваш бывший наставник, пошедший на сделку с тьмой 'ради большего блага'",
			Chapter: ChapterBetrayal,
		},
		"Тень Малгора": {
			Name: "Тень Малгора", HP: 130, Mana: 70, Strength: 20,
			DeathQuote: "Это лишь... тень... истинный ужас... ещё впереди...",
			StoryRole: "Магическая проекция Малгора, испытывающая вашу силу",
			Chapter: ChapterFinalStand,
		},
		"Демон Бездны": {
			Name: "Демон Бездны", HP: 180, Mana: 50, Strength: 25,
			DeathQuote: "Бездна... ждёт... всех... нас...",
			StoryRole: "Древнее зло, освобождённое Малгором в отчаянии",
			Chapter: ChapterFinalStand,
		},
		"Лорд Малгор": {
			Name: "Лорд Малгор", HP: 200, Mana: 100, Strength: 28,
			DeathQuote: "Невозможно... я... бог... тьмы... не может... пасть... от руки... смертного...",
			StoryRole: "Главный антагонист, тёмный лорд, стремящийся поглотить Элдорию",
			Chapter: ChapterFinalStand,
		},
	}
	
	if enemy, ok := enemies[enemyName]; ok {
		return &enemy
	}
	
	// Fallback
	return &Enemy{
		Name: enemyName, HP: 100, Mana: 50, Strength: 15,
		DeathQuote: "Тьма... никогда... не умрёт...",
		StoryRole: "Слуга Тьмы",
		Chapter: chapter,
	}
}

// ==================== СЕТЕВЫЕ ФУНКЦИИ ====================
type pendingAction struct {
	actionType string
	hitPart    BodyPart
	blockPart  BodyPart
	abilityID  int
}

type ServerGame struct {
	players  [2]*Player
	conns    [2]*websocket.Conn
	round    int
	actionCh [2]chan pendingAction
	mu       sync.Mutex
	active   bool
	chapter  StoryChapter
}

var (
	upgrader   = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	serverGame *ServerGame
	gameMu     sync.Mutex
)

func wsHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		fmt.Println("Upgrade error:", err)
		return
	}
	defer conn.Close()

	gameMu.Lock()
	if serverGame == nil {
		serverGame = &ServerGame{round: 1, active: true, chapter: ChapterPrologue}
		serverGame.actionCh[0] = make(chan pendingAction, 1)
		serverGame.actionCh[1] = make(chan pendingAction, 1)
	}

	var playerIndex int
	if serverGame.conns[0] == nil {
		serverGame.conns[0] = conn
		playerIndex = 0
	} else if serverGame.conns[1] == nil {
		serverGame.conns[1] = conn
		playerIndex = 1
	} else {
		gameMu.Unlock()
		sendError(conn, "Server is full")
		return
	}
	gameMu.Unlock()

	fmt.Printf("Player %d connected\n", playerIndex)

	var joinMsg GameMessage
	if err := conn.ReadJSON(&joinMsg); err != nil || joinMsg.Type != MsgJoin {
		sendError(conn, "Expected join message")
		return
	}

	joinData, ok := joinMsg.Data.(map[string]interface{})
	if !ok {
		sendError(conn, "Invalid join data")
		return
	}
	name, _ := joinData["name"].(string)
	if name == "" {
		name = fmt.Sprintf("Player%d", playerIndex+1)
	}

	player := &Player{
		Name:         name,
		HP:           START_HP,
		MaxHP:        START_HP,
		Mana:         START_MANA,
		MaxMana:      START_MANA,
		BaseStrength: 10,
		Strength:     10,
		Gold:         START_GOLD,
		Inventory:    getStartingInventory(),
		Abilities:    []Ability{createAbilities()[1], createAbilities()[2], createAbilities()[3]},
		StoryProgress: ChapterPrologue,
		Quests:        []string{"Победить первого противника", "Найти древний артефакт"},
		Reputation:    map[string]int{"Орден": 50, "Народ": 30, "Торговцы": 40},
	}

	// Отправляем сюжетное вступление первому игроку
	if playerIndex == 0 {
		conn.WriteJSON(GameMessage{
			Type: MsgStoryUpdate,
			Data: StoryUpdateData{
				Chapter: ChapterPrologue,
				Title:   gameStory[ChapterPrologue].Title,
				Text:    gameStory[ChapterPrologue].Description,
			},
		})
	}

	gameMu.Lock()
	serverGame.players[playerIndex] = player
	bothReady := serverGame.players[0] != nil && serverGame.players[1] != nil
	gameMu.Unlock()

	if bothReady && playerIndex == 1 {
		broadcastGameState()
		go gameLoop()
	}

	for {
		var msg GameMessage
		if err := conn.ReadJSON(&msg); err != nil {
			handleDisconnect(playerIndex)
			return
		}

		gameMu.Lock()
		if !serverGame.active {
			gameMu.Unlock()
			return
		}

		switch msg.Type {
		case MsgAction:
			dataMap, ok := msg.Data.(map[string]interface{})
			if !ok {
				continue
			}
			act := pendingAction{actionType: "attack"}
			if at, ok := dataMap["action_type"].(string); ok {
				act.actionType = at
			}
			if hp, ok := dataMap["hit_part"].(float64); ok {
				act.hitPart = BodyPart(hp)
			}
			if bp, ok := dataMap["block_part"].(float64); ok {
				act.blockPart = BodyPart(bp)
			}
			if aid, ok := dataMap["ability_id"].(float64); ok {
				act.abilityID = int(aid)
			}

			if serverGame.active {
				select {
				case serverGame.actionCh[playerIndex] <- act:
				default:
				}
			}
		case MsgChat:
			dataMap, ok := msg.Data.(map[string]interface{})
			if !ok {
				continue
			}
			text, _ := dataMap["text"].(string)
			broadcastUnlocked(GameMessage{
				Type: MsgChat,
				Data: ChatData{Text: fmt.Sprintf("%s: %s", player.Name, text)},
			})
		case MsgInventoryCommand:
			dataMap, ok := msg.Data.(map[string]interface{})
			if !ok {
				continue
			}
			command, _ := dataMap["command"].(string)
			itemIdxFloat, _ := dataMap["item_index"].(float64)
			itemIdx := int(itemIdxFloat)

			switch command {
			case "use":
				if itemIdx >= 0 && itemIdx < len(player.Inventory) && player.Inventory[itemIdx].Type == Consumable {
					player.UseItem(itemIdx)
					broadcastGameState()
				}
			case "equip":
				if itemIdx >= 0 && itemIdx < len(player.Inventory) {
					player.Equip(itemIdx)
					broadcastGameState()
				}
			case "unequip":
				if itemIdx >= 0 && itemIdx < len(player.Equipment) {
					player.TakeOff(itemIdx)
					broadcastGameState()
				}
			}
		case MsgLeave:
			gameMu.Unlock()
			handleDisconnect(playerIndex)
			return
		}
		gameMu.Unlock()
	}
}

func handleDisconnect(playerIndex int) {
	gameMu.Lock()
	defer gameMu.Unlock()

	if serverGame == nil || !serverGame.active {
		return
	}

	fmt.Printf("Player %d disconnected\n", playerIndex)
	serverGame.players[playerIndex] = nil
	serverGame.conns[playerIndex] = nil
	close(serverGame.actionCh[playerIndex])

	other := 1 - playerIndex
	if serverGame.players[other] != nil {
		broadcastUnlocked(GameMessage{
			Type: MsgChat,
			Data: ChatData{Text: "Противник покинул игру!"},
		})
		broadcastUnlocked(GameMessage{
			Type: MsgGameOver,
			Data: GameOverData{
				WinnerName:  serverGame.players[other].Name,
				StoryEnding: "Битва прервана. История ждёт своего продолжения...",
			},
		})
	}

	serverGame.active = false
	if serverGame.players[0] == nil && serverGame.players[1] == nil {
		serverGame = nil
	}
}

func gameLoop() {
	for {
		gameMu.Lock()
		if serverGame == nil || !serverGame.active {
			gameMu.Unlock()
			return
		}
		p0 := serverGame.players[0]
		p1 := serverGame.players[1]

		if p0 == nil || p1 == nil {
			gameMu.Unlock()
			return
		}

		state := GameStateData{
			Players:      []*PlayerState{playerToState(p0), playerToState(p1)},
			Round:        serverGame.round,
			StoryChapter: serverGame.chapter,
		}
		broadcastUnlocked(GameMessage{Type: MsgGameState, Data: state})
		gameMu.Unlock()

		act0, ok0 := <-serverGame.actionCh[0]
		act1, ok1 := <-serverGame.actionCh[1]

		if !ok0 || !ok1 {
			return
		}

		gameMu.Lock()
		if !serverGame.active {
			gameMu.Unlock()
			return
		}

		var results []string
		results = append(results, fmt.Sprintf("--- РАУНД %d ---", serverGame.round))

		// Игрок 0
		if act0.actionType == "ability" {
			if act0.abilityID >= 0 && act0.abilityID < len(p0.Abilities) {
				ab := p0.Abilities[act0.abilityID]
				if p0.Mana >= ab.ManaCost {
					results = append(results, p0.UseAbility(ab, p1))
				} else {
					results = append(results, fmt.Sprintf("%s: нет маны!", p0.Name))
				}
			}
		} else {
			damage := p0.GetStrength()
			if act0.hitPart != act1.blockPart {
				if rand.Intn(100) < CRITICAL_CHANCE {
					damage *= 2
					results = append(results, "КРИТ!")
				}
				defense := p1.GetDefense()
				damage -= defense
				if damage < 0 {
					damage = 0
				}
				p1.SetHP(p1.HP - damage)
				results = append(results, fmt.Sprintf("%s наносит %d урона %s!", p0.Name, damage, p1.Name))
			} else {
				results = append(results, fmt.Sprintf("%s заблокировал удар!", p1.Name))
			}
		}

		// Игрок 1
		if act1.actionType == "ability" {
			if act1.abilityID >= 0 && act1.abilityID < len(p1.Abilities) {
				ab := p1.Abilities[act1.abilityID]
				if p1.Mana >= ab.ManaCost {
					results = append(results, p1.UseAbility(ab, p0))
				}
			}
		} else {
			damage := p1.GetStrength()
			if act1.hitPart != act0.blockPart {
				if rand.Intn(100) < CRITICAL_CHANCE {
					damage *= 2
					results = append(results, "КРИТ!")
				}
				defense := p0.GetDefense()
				damage -= defense
				if damage < 0 {
					damage = 0
				}
				p0.SetHP(p0.HP - damage)
				results = append(results, fmt.Sprintf("%s наносит %d урона %s!", p1.Name, damage, p0.Name))
			} else {
				results = append(results, fmt.Sprintf("%s заблокировал удар!", p0.Name))
			}
		}

		for _, r := range results {
			broadcastUnlocked(GameMessage{Type: MsgChat, Data: ChatData{Text: r}})
		}

		if !p0.IsAlive() || !p1.IsAlive() {
			winner := p1.Name
			if p0.IsAlive() {
				winner = p0.Name
			}
			broadcastUnlocked(GameMessage{
				Type: MsgGameOver,
				Data: GameOverData{
					WinnerName:  winner,
					StoryEnding: gameStory[serverGame.chapter].VictoryText,
				},
			})
			serverGame.active = false
			gameMu.Unlock()
			return
		}

		serverGame.round++
		gameMu.Unlock()
		time.Sleep(1 * time.Second)
	}
}

func broadcastGameState() {
	gameMu.Lock()
	defer gameMu.Unlock()
	if serverGame == nil || !serverGame.active {
		return
	}

	state := GameStateData{
		Players:      []*PlayerState{playerToState(serverGame.players[0]), playerToState(serverGame.players[1])},
		Round:        serverGame.round,
		StoryChapter: serverGame.chapter,
	}
	broadcastUnlocked(GameMessage{Type: MsgGameState, Data: state})
}

func broadcast(msg GameMessage) {
	gameMu.Lock()
	defer gameMu.Unlock()
	broadcastUnlocked(msg)
}

func broadcastUnlocked(msg GameMessage) {
	if serverGame == nil {
		return
	}
	for i, conn := range serverGame.conns {
		if conn != nil && serverGame.players[i] != nil {
			conn.WriteJSON(msg)
		}
	}
}

func sendError(conn *websocket.Conn, text string) {
	conn.WriteJSON(GameMessage{Type: MsgError, Data: ErrorData{Message: text}})
}

func playerToState(p *Player) *PlayerState {
	if p == nil {
		return nil
	}
	return &PlayerState{
		Name:          p.Name,
		HP:            p.HP,
		MaxHP:         p.MaxHP,
		Mana:          p.Mana,
		MaxMana:       p.MaxMana,
		Strength:      p.GetStrength(),
		Gold:          p.Gold,
		Inventory:     p.Inventory,
		Equipment:     p.Equipment,
		Abilities:     p.Abilities,
		Effects:       p.Effects,
		StoryProgress: p.StoryProgress,
	}
}

// ==================== КЛИЕНТ ====================
var (
	wsConn       *websocket.Conn
	myName       string
	myIndex      int = -1
	gameState    *GameStateData
	inGame       = true
	clientReader = bufio.NewReader(os.Stdin)
	inputChan    = make(chan string, 10)
	waitForInput = make(chan struct{}, 1)
)

func startInputListener() {
	for {
		text, err := clientReader.ReadString('\n')
		if err != nil {
			break
		}
		inputChan <- strings.TrimSpace(text)
	}
}

func runWSClient() {
	fmt.Print("Введите адрес сервера (ws://localhost:8080/ws): ")
	addr, _ := clientReader.ReadString('\n')
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "ws://localhost:" + SERVER_PORT + WS_PATH
	}

	conn, _, err := websocket.DefaultDialer.Dial(addr, nil)
	if err != nil {
		fmt.Println("Ошибка подключения:", err)
		return
	}
	wsConn = conn
	defer conn.Close()

	fmt.Print("Введите ваше имя: ")
	name, _ := clientReader.ReadString('\n')
	myName = strings.TrimSpace(name)

	joinMsg := GameMessage{Type: MsgJoin, Data: JoinData{Name: myName}}
	conn.WriteJSON(joinMsg)

	fmt.Println("Подключено! Ожидание начала игры...")

	go startInputListener()
	go clientReadLoop()

	for {
		select {
		case <-waitForInput:
			if !inGame {
				continue
			}
			promptAction()
		}
	}
}

func clientReadLoop() {
	for {
		var msg GameMessage
		if err := wsConn.ReadJSON(&msg); err != nil {
			fmt.Println("\nСоединение разорвано!")
			os.Exit(0)
		}
		handleServerMessage(msg)
	}
}

func handleServerMessage(msg GameMessage) {
	switch msg.Type {
	case MsgGameState:
		data, _ := json.Marshal(msg.Data)
		var gs GameStateData
		json.Unmarshal(data, &gs)
		gameState = &gs

		for i, p := range gameState.Players {
			if p != nil && p.Name == myName {
				myIndex = i
			}
		}

		printGameState()
		select {
		case waitForInput <- struct{}{}:
		default:
		}

	case MsgChat:
		data, _ := json.Marshal(msg.Data)
		var cd ChatData
		json.Unmarshal(data, &cd)
		fmt.Println("\n[Чат]", cd.Text)

	case MsgGameOver:
		data, _ := json.Marshal(msg.Data)
		var gd GameOverData
		json.Unmarshal(data, &gd)
		fmt.Printf("\n========== ИГРА ОКОНЧЕНА ==========\n🏆 %s ПОБЕДИЛ! 🏆\n", gd.WinnerName)
		if gd.StoryEnding != "" {
			fmt.Println("\n📜 ЭПИЛОГ:")
			fmt.Println(gd.StoryEnding)
		}
		inGame = false
		
	case MsgStoryUpdate:
		data, _ := json.Marshal(msg.Data)
		var sd StoryUpdateData
		json.Unmarshal(data, &sd)
		fmt.Println("\n" + strings.Repeat("★", 60))
		fmt.Printf("📖 %s\n", sd.Title)
		fmt.Println(strings.Repeat("★", 60))
		fmt.Println("\n" + sd.Text)
		fmt.Println(strings.Repeat("─", 60) + "\n")
	}
}

func printGameState() {
	if gameState == nil {
		return
	}
	fmt.Printf("\n=== РАУНД %d ===\n", gameState.Round)
	if gameState.StoryChapter >= 0 {
		fmt.Printf("📜 Глава: %s\n", gameStory[gameState.StoryChapter].Title)
	}
	for i, p := range gameState.Players {
		if p == nil {
			continue
		}
		prefix := " "
		if i == myIndex {
			prefix = "▶"
		}
		fmt.Printf("%s %s: HP %d/%d, Мана %d/%d\n", prefix, p.Name, p.HP, p.MaxHP, p.Mana, p.MaxMana)
	}
}

func promptAction() {
	fmt.Println("\n--- ВАШ ХОД ---")
	fmt.Println("1 - Атака")
	fmt.Println("2 - Способность")
	fmt.Println("3 - Инвентарь")
	fmt.Println("4 - Чат")
	fmt.Print("Выбор: ")

	cmd := <-inputChan

	switch cmd {
	case "1":
		hit := chooseBodyPart("Куда атаковать?")
		block := chooseBodyPart("Что защищать?")
		sendAction("attack", hit, block, 0)
		fmt.Println("Действие отправлено. Ожидание противника...")
	case "2":
		if gameState == nil || myIndex == -1 {
			return
		}
		abilities := gameState.Players[myIndex].Abilities
		for i, ab := range abilities {
			fmt.Printf("%d - %s (Мана: %d)\n", i, ab.Name, ab.ManaCost)
		}
		fmt.Print("Номер способности: ")
		abCmd := <-inputChan
		abIdx, _ := strconv.Atoi(abCmd)
		if abIdx >= 0 && abIdx < len(abilities) {
			block := chooseBodyPart("Что защищать?")
			sendAction("ability", 0, block, abIdx)
			fmt.Println("Действие отправлено.")
		}
	case "3":
		fmt.Println("Введите: /use <idx> или /equip <idx>")
		cmdInv := <-inputChan
		parts := strings.Fields(cmdInv)
		if len(parts) >= 2 {
			idx, _ := strconv.Atoi(parts[1])
			sendInventoryCommand(parts[0], idx)
		}
		select {
		case waitForInput <- struct{}{}:
		default:
		}
		return
	case "4":
		fmt.Print("Сообщение: ")
		txt := <-inputChan
		sendChat(txt)
		select {
		case waitForInput <- struct{}{}:
		default:
		}
		return
	default:
		fmt.Println("Неверный выбор")
		select {
		case waitForInput <- struct{}{}:
		default:
		}
		return
	}
}

func chooseBodyPart(prompt string) BodyPart {
	fmt.Println(prompt)
	fmt.Println("0 - голова, 1 - торс, 2 - руки, 3 - ноги")
	fmt.Print("Выбор: ")
	cmd := <-inputChan
	choice, _ := strconv.Atoi(cmd)
	if choice < 0 || choice > 3 {
		choice = 0
	}
	return BodyPart(choice)
}

func sendAction(actionType string, hit, block BodyPart, abilityID int) {
	action := ActionData{ActionType: actionType, HitPart: hit, BlockPart: block, AbilityID: abilityID}
	msg := GameMessage{Type: MsgAction, Data: action}
	if wsConn != nil {
		wsConn.WriteJSON(msg)
	}
}

func sendChat(text string) {
	msg := GameMessage{Type: MsgChat, Data: ChatData{Text: text}}
	if wsConn != nil {
		wsConn.WriteJSON(msg)
	}
}

func sendInventoryCommand(command string, idx int) {
	data := InventoryCommandData{Command: command, ItemIndex: idx}
	msg := GameMessage{Type: MsgInventoryCommand, Data: data}
	if wsConn != nil {
		wsConn.WriteJSON(msg)
	}
}

// ==================== СЕРВЕР ====================
func runWSServer() {
	fmt.Println("=== WebSocket СЕРВЕР ===")
	fmt.Printf("Порт: %s\n", SERVER_PORT)
	fmt.Printf("Адрес: ws://ВАШ_IP:%s%s\n", SERVER_PORT, WS_PATH)

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-c
		fmt.Println("\nОстановка сервера...")
		gameMu.Lock()
		if serverGame != nil {
			serverGame.active = false
		}
		gameMu.Unlock()
		os.Exit(0)
	}()

	http.HandleFunc(WS_PATH, wsHandler)
	err := http.ListenAndServe(":"+SERVER_PORT, nil)
	if err != nil {
		fmt.Println("Ошибка сервера:", err)
	}
}

// ==================== PvE БОЙ С СЮЖЕТОМ ====================
func fightWithStory(player *Player, enemy *Enemy) bool {
	reader := bufio.NewReader(os.Stdin)
	
	// Представление врага с сюжетным контекстом
	fmt.Printf("\n⚔️  ВСТРЕЧА: %s ⚔️\n", enemy.Name)
	if enemy.StoryRole != "" {
		fmt.Printf("📜 %s\n", enemy.StoryRole)
	}
	fmt.Println(strings.Repeat("─", 50))
	
	round := 1
	for player.IsAlive() && enemy.IsAlive() {
		fmt.Printf("\n=== РАУНД %d ===\n", round)
		fmt.Printf("%s: %d HP, %d маны\n", player.GetName(), player.GetHP(), player.GetMana())
		fmt.Printf("%s: %d HP\n", enemy.GetName(), enemy.GetHP())

		fmt.Println("\n--- Ваш ход ---")
		fmt.Println("1 - Обычная атака")
		fmt.Println("2 - Способность")

		var playerHit, playerBlock BodyPart
		var abilityUsed bool
		var chosenAbility Ability

		for {
			fmt.Print("Ваш выбор: ")
			input, _ := reader.ReadString('\n')
			input = strings.TrimSpace(input)
			switch input {
			case "1":
				playerHit = player.Hit()
				playerBlock = player.Block()
				abilityUsed = false
			case "2":
				player.ShowAbilities()
				if len(player.Abilities) > 0 {
					fmt.Print("Выберите способность: ")
					abilityInput, _ := reader.ReadString('\n')
					abilityInput = strings.TrimSpace(abilityInput)
					if idx, err := strconv.Atoi(abilityInput); err == nil && idx >= 0 && idx < len(player.Abilities) {
						chosenAbility = player.Abilities[idx]
						result := player.UseAbility(chosenAbility, enemy)
						fmt.Println(result)
					}
				}
				playerBlock = player.Block()
				abilityUsed = true
			default:
				fmt.Println("Неверный выбор!")
				continue
			}
			break
		}

		player.ApplyEffects()
		enemy.ApplyEffects()
		player.ClearExpiredEffects()
		enemy.ClearExpiredEffects()

		if !abilityUsed {
			enemyHit := enemy.Hit()
			enemyBlock := enemy.Block()

			fmt.Printf("\n%s бьет в %s и защищает %s\n", player.GetName(), playerHit, playerBlock)
			fmt.Printf("%s бьет в %s и защищает %s\n", enemy.GetName(), enemyHit, enemyBlock)

			// Удар игрока
			damagePlayer := player.GetStrength()
			if rand.Intn(100) < CRITICAL_CHANCE {
				damagePlayer *= 2
				fmt.Printf("💥 КРИТИЧЕСКИЙ УДАР! ")
			}
			if playerHit != enemyBlock {
				enemy.SetHP(enemy.GetHP() - damagePlayer)
				fmt.Printf("⚔️ %s наносит %d урона по %s!\n", player.GetName(), damagePlayer, enemy.GetName())
			} else {
				fmt.Printf("🛡️ %s блокирует удар в %s!\n", enemy.GetName(), enemyBlock)
			}

			// Удар врага
			damageEnemy := enemy.GetStrength()
			if rand.Intn(100) < CRITICAL_CHANCE {
				damageEnemy *= 2
				fmt.Printf("💥 КРИТИЧЕСКИЙ УДАР! ")
			}
			if enemyHit != playerBlock {
				player.SetHP(player.GetHP() - damageEnemy)
				fmt.Printf("⚔️ %s наносит %d урона по %s!\n", enemy.GetName(), damageEnemy, player.GetName())
			} else {
				fmt.Printf("🛡️ %s блокирует удар в %s!\n", player.GetName(), playerBlock)
			}
		}

		round++
		if player.IsAlive() && enemy.IsAlive() {
			fmt.Print("\nНажмите Enter для продолжения...")
			reader.ReadString('\n')
		}
	}

	if player.IsAlive() {
		fmt.Printf("\n🏆 %s побеждает!\n", player.GetName())
		if enemy.DeathQuote != "" {
			fmt.Printf("\n💬 Последние слова %s:\n«%s»\n", enemy.Name, enemy.DeathQuote)
		}
		// Награда
		player.Gold += enemy.GoldDrop
		if len(enemy.Loot) > 0 {
			item := enemy.Loot[rand.Intn(len(enemy.Loot))]
			player.Inventory = append(player.Inventory, item)
			fmt.Printf("\n🎁 Вы получили: %s (%d золота)\n", item.Name, enemy.GoldDrop)
			if item.Lore != "" {
				fmt.Printf("📜 %s\n", item.Lore)
			}
		}
		return true
	} else {
		fmt.Printf("\n💀 %s побеждает!\n", enemy.GetName())
		if enemy.DeathQuote != "" {
			fmt.Printf("\n💬 Последние слова %s:\n«%s»\n", enemy.Name, enemy.DeathQuote)
		}
		return false
	}
}

// ==================== ГОРЯЧИЙ СТУЛ ====================
func pvpFight(players []*Player) {
	reader := bufio.NewReader(os.Stdin)
	round := 1
	fmt.Println("\n=== НАЧАЛО PVP БИТВЫ ===")
	fmt.Printf("%s VS %s\n", players[0].Name, players[1].Name)
	fmt.Println("\n📜 Два героя встречаются на арене судьбы. Только один уйдёт живым...")

	for players[0].IsAlive() && players[1].IsAlive() {
		fmt.Printf("\n========== РАУНД %d ==========\n", round)
		fmt.Printf("%s: %d HP | %s: %d HP\n", players[0].Name, players[0].HP, players[1].Name, players[1].HP)

		// Ход первого игрока
		fmt.Printf("\n--- Ход %s ---\n", players[0].Name)
		players[0].Hit()
		players[0].Block()

		fmt.Print("\nНажмите Enter для передачи хода...")
		reader.ReadString('\n')

		// Ход второго игрока
		fmt.Printf("\n--- Ход %s ---\n", players[1].Name)
		players[1].Hit()
		players[1].Block()

		// Расчет урона (упрощенно)
		damage0 := players[0].GetStrength()
		damage1 := players[1].GetStrength()
		players[1].SetHP(players[1].HP - damage0)
		players[0].SetHP(players[0].HP - damage1)

		fmt.Printf("\n%s наносит %d урона\n", players[0].Name, damage0)
		fmt.Printf("%s наносит %d урона\n", players[1].Name, damage1)
		fmt.Printf("\n--- ИТОГИ: %s %d HP | %s %d HP ---\n", players[0].Name, players[0].HP, players[1].Name, players[1].HP)

		round++
		if players[0].IsAlive() && players[1].IsAlive() {
			fmt.Print("\nНажмите Enter для следующего раунда...")
			reader.ReadString('\n')
		}
	}

	fmt.Println("\n========== БИТВА ЗАВЕРШЕНА ==========")
	if players[0].IsAlive() {
		fmt.Printf("\n🏆 %s ПОБЕЖДАЕТ! 🏆\n", players[0].Name)
	} else {
		fmt.Printf("\n🏆 %s ПОБЕЖДАЕТ! 🏆\n", players[1].Name)
	}
}

func createPlayer(index int) *Player {
	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("Введите имя %d-го игрока: ", index)
	name, _ := reader.ReadString('\n')
	name = strings.TrimSpace(name)
	return &Player{
		Name:         name,
		HP:           START_HP,
		MaxHP:        START_HP,
		Mana:         START_MANA,
		MaxMana:      START_MANA,
		BaseStrength: 10,
		Strength:     10,
		Gold:         START_GOLD,
		Inventory:    getStartingInventory(),
		Abilities:    []Ability{createAbilities()[1], createAbilities()[2], createAbilities()[3]},
		StoryProgress: ChapterPrologue,
	}
}

// ==================== MAIN ====================
func main() {
	rand.Seed(time.Now().UnixNano())
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("=== ВЫБОР РЕЖИМА ИГРЫ ===")
	fmt.Println("1 - Одиночная игра (Сюжетная кампания)")
	fmt.Println("2 - Мультиплеер (Горячий стул)")
	fmt.Println("3 - Мультиплеер (По сети - Сервер)")
	fmt.Println("4 - Мультиплеер (По сети - Клиент)")
	fmt.Print("Ваш выбор: ")

	mode, _ := reader.ReadString('\n')
	mode = strings.TrimSpace(mode)

	switch mode {
	case "1":
		fmt.Println("\n" + strings.Repeat("✨", 30))
		fmt.Println("🗡️  ОДИНОЧНАЯ КАМПАНИЯ  🗡️")
		fmt.Println(strings.Repeat("✨", 30))
		
		printStoryIntroduction()
		
		fmt.Print("Введите имя вашего рыцаря: ")
		playerName, _ := reader.ReadString('\n')
		playerName = strings.TrimSpace(playerName)

		player := &Player{
			Name:         playerName,
			HP:           START_HP,
			MaxHP:        START_HP,
			Mana:         START_MANA,
			MaxMana:      START_MANA,
			BaseStrength: 10,
			Strength:     10,
			Gold:         START_GOLD,
			Inventory:    getStartingInventory(),
			Abilities:    []Ability{createAbilities()[1], createAbilities()[2], createAbilities()[3]},
			StoryProgress: ChapterPrologue,
			Quests:        []string{"Победить первого противника", "Достичь столицы"},
		}

		// Сюжетная прогрессия
		chapters := []StoryChapter{ChapterPrologue, ChapterDarkRising, ChapterBetrayal, ChapterFinalStand}
		
		for _, chapter := range chapters {
			printChapterIntro(chapter)
			fmt.Print("Нажмите Enter чтобы продолжить...")
			reader.ReadString('\n')
			
			enemy := createStoryEnemy(chapter)
			fmt.Printf("\n⚔️  БИТВА: %s ⚔️\n", enemy.Name)
			fmt.Printf("📜 %s\n", enemy.StoryRole)
			fmt.Print("Нажмите Enter чтобы начать бой...")
			reader.ReadString('\n')

			if fightWithStory(player, enemy) {
				printVictoryStory(chapter)
				
				// Восстановление между битвами
				if chapter < ChapterFinalStand {
					healAmount := HEAL_BETWEEN_BOSS
					player.SetHP(player.HP + healAmount)
					player.Mana = player.MaxMana
					fmt.Printf("💚 Вы восстановились: +%d HP, мана восполнена.\n", healAmount)
					
					// Выбор: магазин или продолжить
					fmt.Println("\nЧто будете делать?")
					fmt.Println("1 - Посетить торговца")
					fmt.Println("2 - Продолжить путь")
					fmt.Print("Выбор: ")
					choice, _ := reader.ReadString('\n')
					choice = strings.TrimSpace(choice)
					
					if choice == "1" {
						merchant := Merchant{
							Name: "Старый торговец",
							Dialogue: "Приветствую, герой! У меня есть товары для тех, кто сражается со тьмой.",
							StoryHint: "Говорят, на севере видели странного путника в чёрном плаще...",
							Items: []Item{
								{Name: "Зелье маны", Type: Consumable, PlusMana: 30, Price: 30, Lore: "Синий эликсир, восстанавливающий магическую силу."},
								{Name: "Свиток защиты", Type: Consumable, PlusHP: 0, Price: 50, Lore: "Древний свиток с заклинанием временной защиты."},
							},
						}
						fmt.Printf("\n🏪 %s\n", merchant.Name)
						fmt.Println(merchant.Dialogue)
						if merchant.StoryHint != "" {
							fmt.Printf("🤫 «%s»\n", merchant.StoryHint)
						}
						fmt.Println("\nТовары:")
						for i, item := range merchant.Items {
							fmt.Printf("%d. %s - %d золота", i+1, item.Name, item.Price)
							if item.Lore != "" {
								fmt.Printf("\n   📜 %s", item.Lore)
							}
							fmt.Println()
						}
						fmt.Print("\nКупить предмет? (номер или 0 для отказа): ")
						buyChoice, _ := reader.ReadString('\n')
						buyChoice = strings.TrimSpace(buyChoice)
						if idx, err := strconv.Atoi(buyChoice); err == nil && idx > 0 && idx <= len(merchant.Items) && player.Gold >= merchant.Items[idx-1].Price {
							item := merchant.Items[idx-1]
							player.Gold -= item.Price
							player.Inventory = append(player.Inventory, item)
							fmt.Printf("✅ Вы купили %s за %d золота!\n", item.Name, item.Price)
						}
					}
					fmt.Print("\nНажмите Enter для перехода к следующей главе...")
					reader.ReadString('\n')
				}
			} else {
				printDefeatStory(chapter)
				break
			}
		}
		
		if player.IsAlive() {
			fmt.Println("\n" + strings.Repeat("🎉", 30))
			fmt.Println("🏆 КАМПАНИЯ ЗАВЕРШЕНА! 🏆")
			fmt.Println(strings.Repeat("🎉", 30))
			fmt.Printf("\nГерой %s спас Элдорию!\n", player.Name)
			fmt.Println("Ваше имя будет воспеваться в легендах...")
		}

	case "2":
		fmt.Println("\n=== ГОРЯЧИЙ СТУЛ ===")
		players := make([]*Player, 2)
		for i := 0; i < 2; i++ {
			players[i] = createPlayer(i + 1)
		}
		pvpFight(players)

	case "3":
		runWSServer()

	case "4":
		runWSClient()

	default:
		fmt.Println("Неверный выбор")
	}
}
