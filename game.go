package main

import (
	"math"
	"math/rand/v2"
	"time"
)

// Game units: arena is 800x500, time in seconds.
const (
	arenaW        = 2000.0 // defaults: config.json court.length / court.width (x is the length)
	arenaH        = 1000.0
	speed         = 180.0 // default walk speed
	pichuRadius   = 16.0  // defaults of pichu.radius / snorlax.radius: the size the placeholder art was drawn at
	snorlaxRadius = 24.0
	spawnHalfGap  = 200.0 // each player starts this far from the middle of the court
	groundZ       = 12.0  // a target above this height counts as airborne
	flyRiseTime   = 0.25  // seconds Charizard takes to climb to its flying height, and to come down
	slamRadius    = 70.0  // the default of snorlax.slam_radius
	slamDamage    = 20
	maxHP         = 100 // default
)

// Characters ("kinds"). A player slot (0 or 1, the order of joining) holds whichever one its player picked;
// with the default NewGame, slot 0 is Pichu and slot 1 is Snorlax.
const (
	pichu      = 0
	snorlax    = 1
	charizard  = 2
	chikorita  = 3
	vulpix     = 4
	rowlet     = 5
	magikarp   = 6
	ash        = 7
	machamp    = 8
	gengar     = 9
	jigglypuff = 10
	greninja   = 11
	golem      = 12
	eevee      = 13
	pikachu    = 14 // the new Pikachu: its tail is a sword (pikachu.go)
	mew        = 15 // Teleport, Photon Geyser, Zen Headbutt (mew.go)
	// kinds is how many characters a player can pick. Gyarados is not one of them: it is what Magikarp becomes, so it
	// is a kind a player can be in (Player.Kind, and everything indexed by kind) but never chooses.
	kinds    = 16
	gyarados = kinds
	forms    = kinds + 1 // every kind a player can be in
	dummy    = kinds + 1 // the practice dummy: only ever the computer's, in the room that practises on it
	allForms = kinds + 2
)

// Input is the only thing a client controls: which keys are held. Skill is the
// space bar; what it does depends on the character (dash or jump).
type Input struct {
	DX       int  `json:"dx"`
	DY       int  `json:"dy"`
	Skill    bool `json:"skill"`
	Beam     bool `json:"beam"`    // Snorlax only: Hyper Beam
	Thunder  bool `json:"thunder"` // Pichu only: Thunder
	Ball     bool `json:"ball"`    // Pichu only: Electro Ball
	Punch    bool `json:"punch"`   // Snorlax only: Ice Punch
	Fire     bool `json:"fire"`    // Charizard only: Fire Breath
	Toss     bool `json:"toss"`    // Charizard only: Seismic Toss
	Razor    bool `json:"razor"`   // Chikorita only: Razor Leaf
	Vine     bool `json:"vine"`    // Chikorita only: Vine Whip
	Storm    bool `json:"storm"`   // Vulpix only: Ice Storm
	Freeze   bool `json:"freeze"`  // Vulpix only: Freeze Beam
	Arrow    bool `json:"arrow"`   // Rowlet only: Arrows
	Twister  bool `json:"twister"` // Rowlet only: Tornado
	Tail     bool `json:"tail"`    // Gyarados only: Tail whip
	Comet    bool `json:"comet"`   // Machamp only: Comet Punch
	Rock     bool `json:"rock"`    // Golem only: Rock Tomb
	Mega     bool `json:"mega"`    // Ash only: Megaton Punch (his ultimate: a person's comes from Ult, see personsInput; it needs the charge full)
	Tree     bool `json:"tree"`    // Ash only, and only a person's: Tree Slam (the page's second button; personsInput turns it into Skill)
	Volley   bool `json:"volley"`  // Ash only, and only a person's: the volley of punches (the page's main button; personsInput turns Skill into this)
	Kick     bool `json:"kick"`    // Ash only, and only the computer's (a person's is dropped on the way in): High Jump Kick, which is Machamp's Skill
	Clone    bool `json:"clone"`   // Greninja only: Substitute (the clones)
	Star     bool `json:"star"`    // Greninja only: Water Shuriken
	Pounce   bool `json:"pounce"`  // Eevee only: Pounce
	Photon   bool `json:"photon"`  // Mew only: Photon Geyser (aimed, see CastX)
	Headbutt bool `json:"zen"`     // Mew only: Zen Headbutt
	Ram      bool `json:"ram"`     // Eevee only: Ram
	Roll     bool `json:"roll"`    // Jigglypuff only: Roll Kick
	Jump     bool `json:"jump"`    // Jigglypuff (cast in the air it stomps a foe there down) and Pikachu (from the ground): Jump; Jigglypuff's Sing is its ultimate, on Ult
	Spin     bool `json:"spin"`    // Pikachu only: Spin
	GFire    bool `json:"gfire"`   // Gengar only: Ghost Fire
	Ult      bool `json:"ult"`     // the third skill (Z, the ultimate): it works once the character's charge is full
	SBall    bool `json:"sball"`   // Gengar only: Shadow Ball (aimed like the Vine Whip, see CastX)
	Slide    bool `json:"slide"`   // Golem only: Rock Slide, the lobbed boulder (aimed by CastX/CastY, whose length is how far)
	// The stick's exact direction, a vector of any length (0,0 = none). Walking stays 8-way on DX/DY; this
	// only aims the Electro Ball and the Ice Punch. A keyboard sends none and aims along DX/DY.
	AimX float64 `json:"ax"`
	AimY float64 `json:"ay"`
	// The direction a skill that is aimed before it is cast goes (the Tail whip, the Vine whip, the Electro Ball): the page lets the player drag the
	// button's own stick while it is held and sends the cast when it is let go. (0,0) = no direction chosen: at the opponent.
	CastX float64 `json:"tx"`
	CastY float64 `json:"ty"`
	// The direction the Freeze Beam's landing point and the Rock Tomb's ring are steered while the skill runs, on a phone: the page lets the player drag the
	// skill's own button (the right stick). (0,0) = not steering with it: the walk keys / left stick steer as before (a keyboard, a computer player).
	SteerX float64 `json:"sx"`
	SteerY float64 `json:"sy"`
	// A phone is holding the steered skill's own button (the right stick): the Rock Tomb's ring is moved by that button alone (never the left stick) and
	// letting it go is what casts it, even if it was never dragged.
	Pad bool `json:"pad"`
}

type Player struct {
	Kind int     `json:"k"` // which character this slot plays: pichu, snorlax, charizard, chikorita, vulpix or rowlet
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Z    float64 `json:"z"` // height above ground; the screen position is (X, Y-Z)
	VZ   float64 `json:"-"`
	HP   int     `json:"hp"`
	In   Input   `json:"-"`
	// The ultimate's charge, 0..Ultimate.Max of the character; only a character that has an ultimate gains any.
	Charge float64 `json:"uc"`
	Lifted bool    `json:"-"` // Thousand Volt has Pichu off the ground (so nothing else's Z is touched)
	// The cast bar (the gathering of a skill, filling left to right) and the channel bar (the rooted time after it, running out right to left): what is left and the whole of it, for the page (castbar.go).
	CastT     float64 `json:"cst,omitempty"`
	CastD     float64 `json:"csd,omitempty"`
	ChanT     float64 `json:"cht,omitempty"`
	ChanD     float64 `json:"chd,omitempty"`
	bars      barTracks
	thunderT  float64 // Thunder: seconds to its last bolt, worked out for the channel bar
	VoltRootT float64 `json:"-"`   // Thousand Volt: seconds Pichu is still rooted after its bolts went out (channeling_duration)
	GvRootT   float64 `json:"-"`   // Giant Vines: seconds Chikorita is still rooted after the head went out (channeling_duration)
	GlaRootT  float64 `json:"-"`   // Glaciate: seconds Vulpix is still held (no walking, no skills) after its gathering, up to channeling_duration
	UltT      float64 `json:"uct"` // Thousand Volt: seconds of its gathering left (Pichu is rooted meanwhile)
	// Brave Bird (Rowlet's ultimate): it is diving (rooted, out of the player's hands) at (BirdTX, BirdTY);
	// Juggle is a body it threw up: Held in the air for JuggleT more seconds (-1 once they are over and it is coming down).
	BirdDive   bool       `json:"bbd"`
	BirdTX     float64    `json:"btx"` // where the dive is going (for the page: which way the bird of light faces)
	BirdTY     float64    `json:"bty"`
	Juggle     bool       `json:"-"`
	Tw         spinParams `json:"-"` // what the tornado that holds it does (set when it is caught), and the height it was caught at
	TwZ0       float64    `json:"-"`
	TwUlt      bool       `json:"-"` // the tornado that holds it is an ultimate's (its damage is counted as one)
	JuggleT    float64    `json:"-"`
	JuggleH    float64    `json:"-"` // the height it was thrown to (Brave Bird's launch_height, the Uppercut's)
	JuggleFree bool       `json:"-"` // the throw leaves it free to act in the air (the Uppercut's free_in_air): not Held, only its height is kept
	JuggleFall int        `json:"-"` // the damage it takes when it lands from the throw (the Rain Whirlpool's geyser; 0 = none)

	FX           int          `json:"fx"` // last non-zero direction held; a dash with no keys goes this way, and so does the ball
	FY           int          `json:"fy"`
	AimX         float64      `json:"ax"` // unit vector the Electro Ball and the Ice Punch go along: the stick's, else the last direction held
	AimY         float64      `json:"ay"`
	DashT        float64      `json:"vd"`  // Volt Tackle: seconds of the dash left
	DashX, DashY float64      `json:"-"`   // unit dash direction
	DashCD       float64      `json:"dcd"` // cooldowns are sent so the client can draw their countdown
	VoltLeft     int          `json:"vn"`  // uses left in the running chain (0 = no chain: the next press starts one)
	VoltT        float64      `json:"vw"`  // seconds left to spend them before the cooldown starts anyway
	VoltHit      bool         `json:"-"`   // this dash has already struck
	VoltTailT    float64      `json:"vtt"` // Volt Tackle tail slap: seconds of the step-and-slap after the dash left
	VoltTailX    float64      `json:"vtx"` // unit direction of that step: the dash direction, carried on
	VoltTailY    float64      `json:"vty"`
	VoltTailHits map[int]bool `json:"-"`  // foes this tail slap (tail or its silver slash) has already struck: one tail_damage each
	ParalyzeT    float64      `json:"pz"` // seconds of paralysis recovery left: walking slowed, skills normal
	ParalyzeMax  float64      `json:"-"`  // the full recovery time this paralysis started with (for the slow curve)

	// Hyper Beam: charge (BeamT) -> sweep (SweepT) -> recharge (RechargeT).
	// The client draws the warning fan, the rotating beam and "must recharge" from these.
	BeamT     float64 `json:"bt"` // seconds of charge left
	SweepT    float64 `json:"st"` // seconds of sweep left
	RechargeT float64 `json:"rt"` // seconds of recovery left
	BeamX     float64 `json:"bx"` // aim (unit vector toward the opponent), locked when the beam is used
	BeamY     float64 `json:"by"`
	BeamA     float64 `json:"ba"`  // beam angle from the facing in degrees, counter-clockwise on screen is positive
	SweepID   int     `json:"-"`   // counts this player's sweeps
	SweptHit  bool    `json:"-"`   // the sweep has hit its target at least once
	BeamHitCD float64 `json:"-"`   // until the beam may hit again (hyper_beam.hit_interval); 0 = it may now
	BeamCD    float64 `json:"bcd"` // counted from the moment the beam is used
	JumpCD    float64 `json:"jcd"` // counted from the moment of take-off

	// Thunder: a shadow chases the opponent, then bolts hit wherever it is.
	// ThunderLeft is the number of bolts still to come (0 = no cast running).
	ThunderLeft int     `json:"tn"`
	ThunderIn   float64 `json:"ti"` // seconds until the next bolt
	ShadowX     float64 `json:"sx"`
	ShadowY     float64 `json:"sy"`
	// ThunderFixed: the cast was put on a spot by hand, so the shadow stays there.
	ThunderFixed bool    `json:"-"`
	ThunderCD    float64 `json:"tcd"` // counted from the moment the cast starts

	// Ice Punch (Snorlax): charge time left, dash distance left (> 0 while dashing), recovery time left.
	PunchT       float64 `json:"ut"`
	PunchLeft    float64 `json:"ud"`
	PunchRecover float64 `json:"ur"`
	PunchDX      float64 `json:"udx"` // unit direction of the dash
	PunchDY      float64 `json:"udy"`
	PunchCD      float64 `json:"pcd"` // counted from the moment the charge starts
	PunchID      int     `json:"-"`   // counts the punches, so one punch hits a ball once
	AtkID        int     `json:"-"`   // the number (Game.newAttack) of the Volt Tackle dash or the lick going on, so it hurts a solid once
	PunchHit     bool    `json:"-"`
	FrozenT      float64 `json:"fz"` // seconds left frozen: no moving, no skills

	// Electro Ball: BallT is the charge time left (0 = not charging).
	BallT    float64 `json:"kt"`
	BallLock bool    `json:"-"` // the throw goes the way the player chose, not after the opponent
	BallDX   float64 `json:"-"` // that way: the left stick does not turn it while it charges
	BallDY   float64 `json:"-"`
	BallCD   float64 `json:"ecd"` // counted from the moment the charge starts

	// Charizard. Fly: seconds of flight left (the height follows in Z) and the cooldown, which starts on landing.
	FlyT  float64 `json:"ft"`
	FlyCD float64 `json:"fcd"` // (the Gigantamax Charizard's Inferno uses this cooldown too: it is on the same button)
	// Inferno (the Gigantamax Charizard's main skill): the seconds left of the calling, in which it stands rooted while its bird grows in the sky.
	InfT float64 `json:"it"`
	// Meteor Shower (the Gigantamax Charizard): the wind-up left and the way it was aimed; and, on a body it has caught,
	// whose shower (slot + 1) and where in the lane it is.
	MetT     float64 `json:"mtt"`
	MetX     float64 `json:"mtx"`
	MetY     float64 `json:"mty"`
	MetBy    int     `json:"-"`
	MetOff   float64 `json:"-"`
	MetAlong float64 `json:"-"`
	// Fire Breath: seconds of breathing left, and how many of the config's quantity have left the mouth.
	BreathT                 float64 `json:"ht"`
	GlaSpotted, RockSpotted bool    `json:"-"` // Frozen World / Rock Slide goes to a spot dragged out by hand, not at a foe
	GlaSpotX, GlaSpotY      float64 `json:"-"`
	WhirlSpotted            bool    `json:"-"` // the Rain Whirlpool likewise
	WhirlSpotX, WhirlSpotY  float64 `json:"-"`
	UltSpotted              bool    `json:"-"` // Giant Vines, Brave Bird, Psystrike, Infernal Burst: placed by hand (see spotCast)
	UltChase                bool    `json:"-"` // that spot was only where it starts (禁用自動攻擊): from there it hunts the foe as a tap cast would
	UltSpotX, UltSpotY      float64 `json:"-"`
	RockSpotX, RockSpotY    float64 `json:"-"`
	SprayDX, SprayDY        float64 `json:"-"` // the way the breath or the bubbles go (see sprayDir)
	SprayFixed              bool    `json:"-"` // that way was aimed by hand, so it stays
	BreathN                 int     `json:"-"`
	BreathCD                float64 `json:"hcd"` // counted from the moment the breath starts
	BreathLeft              float64 `json:"-"`   // the full duration, to tell how far along the breath is
	// Seismic Toss: TossPhase is tossNone, tossDash (running at the target), tossRise (carrying it up) or tossFall.
	TossAir bool `json:"-"` // the toss began in flight
	// Greninja: the X Slash run (distance left, its unit direction, whether it has hit) and the three cooldowns.
	GrDash    float64 `json:"gxs,omitempty"`
	GrDX      float64 `json:"gxx,omitempty"`
	GrDY      float64 `json:"gxy,omitempty"`
	GrHits    int     `json:"-"` // the foes (a bit each) the X Slash has cut already: it passes through, and cuts each once
	GrXCD     float64 `json:"gxcd"`
	GrSplitCD float64 `json:"gscd"`
	GrStarCD  float64 `json:"gwcd"`
	GrSpotted bool    `json:"gsp,omitempty"` // the giant shuriken being gathered goes to a spot dragged out by hand (GrSpotX, GrSpotY)
	GrSpotX   float64 `json:"gsx,omitempty"`
	GrSpotY   float64 `json:"gsy,omitempty"`
	SlashN    int     `json:"-"` // Rowlet: air slashes thrown in the drift that is running
	TossFoe   int     `json:"-"` // the slot it has caught plus one, while it is carrying it up and down (0: not recorded, the nearest foe)
	TossPhase int     `json:"gp"`
	TossLeft  float64 `json:"-"` // dash distance left
	TossDX    float64 `json:"gdx"`
	TossDY    float64 `json:"gdy"`
	TossCD    float64 `json:"gcd"` // counted from the moment the dash starts
	Held      bool    `json:"hd"`  // caught in a Seismic Toss: cannot move or act until it lands

	// Chikorita's Leaf Slash: LeafPhase is leafNone, leafHop or leafSlash; LeafT the seconds left in the hop or the
	// current swing, LeafN the swings done so far, LeafK how far along the hop or the swing is (0..1), which the
	// client draws the blade from.
	LeafPhase int     `json:"lp"`
	LeafT     float64 `json:"-"`
	LeafN     int     `json:"ln"`
	LeafK     float64 `json:"lk"`
	LeafHit   bool    `json:"-"` // this swing has already struck
	LeafDX    float64 `json:"-"` // the hop's unit direction
	LeafDY    float64 `json:"-"`
	LeafCD    float64 `json:"lcd"` // counted from the start of the hop

	// Razor Leaf cooldown; Vine Whip: seconds of swing left, the angle each vine is at now (degrees off the aim,
	// they swing in from sweep_angle to 0), the locked aim, whether it has struck, and the cooldown.
	RazorCD     float64 `json:"rcd"`
	VineChargeT float64 `json:"vc"` // seconds of unfurling left before the swing; the aim is locked from the cast
	VineRecT    float64 `json:"vr"` // seconds of recovery left after the swing
	VineT       float64 `json:"vt"`
	VineA       float64 `json:"va"`
	VineX       float64 `json:"vx"`
	VineY       float64 `json:"vy"`
	VineHit     bool    `json:"-"`
	VineCD      float64 `json:"vcd"`
	BoundWater  bool    `json:"bw,omitempty"` // the bind is water (Greninja's X Slash), drawn blue instead of as a vine
	BoundT      float64 `json:"bd"`           // seconds left bound by a vine: cannot walk or use a movement skill

	// Vulpix. Frost Field: seconds of the ride left, where the last bit of frost was laid, the cooldown.
	FrostT  float64 `json:"yt"`
	FrostX  float64 `json:"-"`
	FrostY  float64 `json:"-"`
	FrostCD float64 `json:"ycd"`
	Rode    bool    `json:"-"` // it slid this tick (so the walking code leaves it alone, including on the tick the ride ends in)
	// Ice Storm: strikes still to come (0 = no storm), seconds to the next one, where the storm is, hits so far this cast.
	StormLeft        int     `json:"wn"`
	StormIn          float64 `json:"-"`
	StormX           float64 `json:"wx"`
	StormY           float64 `json:"wy"`
	StormHits        int     `json:"-"`
	StormDX, StormDY float64 `json:"-"`             // the way the Ice Storm runs while it has no foe in sight to chase
	TwistDX, TwistDY float64 `json:"-"`             // the way the charging tornado will be sent
	TwistFixed       bool    `json:"-"`             // that way was aimed by hand, so it is also where it appears
	ArrowDX          float64 `json:"adx,omitempty"` // the way the arrows being aimed will leave: the page draws the warning along it
	ArrowDY          float64 `json:"ady,omitempty"`
	ArrowFixed       bool    `json:"afx,omitempty"` // that way was aimed by hand, so it stays
	StormCD          float64 `json:"wcd"`
	// Freeze Beam: seconds of control left (0 = no beam), where the beam ends on the ground, the cooldown.
	FBeamT  float64 `json:"zt"`
	FBeamX  float64 `json:"zx"`
	FBeamY  float64 `json:"zy"`
	FBeamCD float64 `json:"zcd"`
	// Where the beam really ends: the stick's spot, or where the first opponent stops it. FBeamIn is the time to the next
	// hit, FBeamHits the hits so far this cast.
	FBeamEX   float64 `json:"zex"`
	FBeamEY   float64 `json:"zey"`
	FBeamIn   float64 `json:"-"`
	FBeamHits int     `json:"-"`

	// Rowlet. Tailwind: seconds of drift left, the unit heading it is on now, which way it turns (+1 or -1), the cooldown.
	DriftT  float64 `json:"mt"`
	DriftX  float64 `json:"-"`
	DriftY  float64 `json:"-"`
	DriftS  float64 `json:"-"`
	DriftCD float64 `json:"mcd"`
	// Arrows: the cooldown. SlowT is the seconds left slowed by an arrow (any player can be).
	ArrowCD float64 `json:"acd"`
	ArrowT  float64 `json:"at"` // seconds of aiming left before the volley leaves (0 = not aiming)
	SlowT   float64 `json:"sl"`
	SlowK   float64 `json:"-"` // the share of its walking speed the slow takes: the strongest of the slows it is under (see slow)
	// Tornado: seconds of charge left, seconds of recovery left after it is let go, the cooldown.
	TwistT    float64 `json:"qt"`
	TwistRecT float64 `json:"qr"`
	TwistCD   float64 `json:"qcd"`
	// Twirl is what a tornado is doing to this player: twirlNone, twirlSpin (carried up and spun) or twirlFall.
	// Held is set through both, so it cannot move or act; TwirlIn is the seconds to the next spin damage.
	Twirl   int     `json:"tw"`
	TwirlIn float64 `json:"-"`

	// Magikarp: seconds of the jump left (0 = on the ground), the cooldown, the landings so far (it evolves at
	// evolve_hops of them).
	HopLeft float64 `json:"ot"`
	HopCD   float64 `json:"ocd"`
	Hops    int     `json:"hn"`
	// Grass and what a foe knows of a character standing in it (grass.go). Grass: it stands in a patch; Unseen: no foe can see it;
	// Gone: this record is what a foe's page is sent in its place; SeenX, SeenY: where it was last seen.
	Grass   bool    `json:"gr,omitempty"`
	Unseen  bool    `json:"un,omitempty"`
	Gone    bool    `json:"gone,omitempty"`
	SeenX   float64 `json:"-"`
	SeenY   float64 `json:"-"`
	RevealT float64 `json:"-"` // seconds a skill it used still shows it
	// Magikarp's Bubble Beam (bubblebeam.go): seconds of the beam left, how many bubbles it has blown, the full duration, the cooldown.
	BubbleT    float64 `json:"bbt,omitempty"`
	BubbleN    int     `json:"-"`
	BubbleLeft float64 `json:"-"`
	BubbleCD   float64 `json:"bbcd"`
	// Gyarados: Surf (see stepGyarados). SurfT is the seconds of calling the wave left (rooted), SurfLeft the distance
	// the wave still runs (> 0 = riding it), SurfX/SurfY the way it runs (unit vector, fixed at the press). WaveCD is
	// its cooldown, TailCD the tail whip's.
	SurfT    float64 `json:"sft"`
	SurfLeft float64 `json:"sfl"`
	SurfX    float64 `json:"sfx"`
	SurfY    float64 `json:"sfy"`
	WaveCD   float64 `json:"wvcd"`
	TailCD   float64 `json:"tlcd"`
	// A body a Surf wave has swept up: the slot of the Gyarados that carries it + 1 (0 = none; the page draws the
	// water around it), where across the wave it rides, and the seconds to the next carry_damage.
	SurfBy  int     `json:"sfb,omitempty"`
	SurfOff float64 `json:"-"`
	SurfIn  float64 `json:"-"`
	// Eevee (eevee.go). The Quick Attack chain: running (EvChain), the blow it is at (EvN), the seconds of its window left and its cooldown (EvCD), whether a press waits
	// for the blow in progress (EvQ) and the key is held (EvHeld); EvPhase is 0 nothing, 1 the sidestep, 2 the leap (EvT seconds of it left, EvLeft the distance left, along
	// (EvDX, EvDY); the sidestep goes along (EvSX, EvSY)), EvHits the slots the leap has hurt already. Pounce: PoLeft seconds left of the jump (PoCD its cooldown), at slot
	// PoTarget-1, over (PoX0, PoY0) to (PoTX, PoTY) by PoTS seconds, PoSmashed once the foe has been slapped down. Ram: EvRide while its wave runs, EvFlameN the flames burst on
	// the way, and the flames that burst where it ended (EvFinLeft more, the next in EvFinIn, round (EvFinX, EvFinY)).
	EvChain    bool    `json:"-"`
	EvN        int     `json:"evn"`
	EvWin      float64 `json:"-"`
	EvCD       float64 `json:"evcd"`
	EvQ        bool    `json:"-"`
	EvHeld     bool    `json:"-"`
	EvPhase    int     `json:"evp"`
	EvT        float64 `json:"evt"`
	EvDX       float64 `json:"evx"`
	EvDY       float64 `json:"evy"`
	EvSX       float64 `json:"-"`
	EvSY       float64 `json:"-"`
	EvLeft     float64 `json:"-"`
	EvHits     int     `json:"-"`
	PoLeft     float64 `json:"pol"`
	PoCD       float64 `json:"pocd"`
	PoZ0       float64 `json:"-"` // the height Eevee slapped from, and the seconds it still hangs there before it dives
	PoPause    float64 `json:"poh"`
	PoChargeT  float64 `json:"poc"` // seconds of Pounce's gathering of water left (rooted)
	PoTarget   int     `json:"-"`
	PoPillarN  int     `json:"-"` // pillars raised so far (3 = done), the seconds to the next, and whoever pushed this player along (slot+1) with the seconds and speed left
	PoPillarIn float64 `json:"-"`
	PshBy      int     `json:"-"`
	PshT       float64 `json:"-"`
	PshVX      float64 `json:"-"`
	PshVY      float64 `json:"-"`
	PoSmashed  bool    `json:"-"`
	PoX0       float64 `json:"-"`
	PoY0       float64 `json:"-"`
	PoTX       float64 `json:"-"`
	PoTY       float64 `json:"-"`
	PoTS       float64 `json:"-"`
	EvRide     bool    `json:"-"`
	EvEmb      bool    `json:"emb,omitempty"` // the Gigantamax Eevee's hug is on (calling or riding): what it carries is drawn into its fur
	StarCD     float64 `json:"stcd"`          // the Swift Stars' cooldown
	FurT       float64 `json:"fur,omitempty"` // seconds left wrapped in a ball of Eevee's fur (the Gigantamax Hug)
	SandCD     float64 `json:"sdcd"`          // Sand-Attack's cooldown
	StarT      float64 `json:"-"`             // seconds Eevee is still calling stars (rooted)
	SandT      float64 `json:"-"`             // seconds Eevee is still pawing (rooted)
	EvFlameN   int     `json:"-"`
	EvFinLeft  int     `json:"-"`
	EvFinIn    float64 `json:"-"`
	EvFinX     float64 `json:"-"`
	EvFinY     float64 `json:"-"`
	// Mew (mew.go): the cooldowns of Teleport and Photon Geyser, the main key as of last tick, whether a Zen Headbutt ride is on and the time to its next orb.
	MwCD       float64 `json:"mwcd,omitempty"`
	PhCD       float64 `json:"phcd,omitempty"`
	PhT        float64 `json:"-"` // seconds left gathering Photon Geyser (rooted); the page reads it off the cast bar
	PhDX, PhDY float64 `json:"-"` // the way the gathering ball will go
	PhFixed    bool    `json:"-"` // that way was aimed by hand, so it stays
	MwHeld     bool    `json:"-"`
	MwRide     bool    `json:"mwr,omitempty"`
	MwRun      float64 `json:"-"` // how far the ride has run (it paces the orbs)
	MwFx       int     `json:"-"` // how many of the ride's kick bursts (start, middle) have fired; the throw at the end is the third
	// Zen Headbutt before its charge (stepZen): the phase (0 = none), its seconds left, where the wave was cast from and how far its front is, the foes it caught
	// (a bit per slot) and the two ends of the dive.
	ZenPhase       int     `json:"zph,omitempty"`
	ZenT           float64 `json:"-"`
	ZenWave        int     `json:"-"` // the wave: 0 none, going out, coming back
	ZenX, ZenY     float64 `json:"-"`
	ZenFront       float64 `json:"-"`
	ZenCaught      int     `json:"-"`
	ZenFromX       float64 `json:"-"`
	ZenFromY       float64 `json:"-"`
	ZenToX, ZenToY float64 `json:"-"`
	MwOrbN         int     `json:"-"` // orbs this ride has dropped (they go left and right in turn)
	// Psystrike: seconds the ball is still held, and the orbs that have left it.
	PsStormT float64 `json:"pst,omitempty"`
	PsShot   int     `json:"-"`
	PsBlack  int     `json:"-"` // how many of those were black
	// Mew's mark on this player (Photon Geyser): seconds left, and the slot plus one of the Mew that made it.
	PsyT  float64 `json:"psy,omitempty"`
	PsyBy int     `json:"-"`
	// Knocked away along the ground by Zen Headbutt (stepSlides): seconds left, velocity and the damage taken where it stops.
	SlideT   float64 `json:"-"`
	SlideVX  float64 `json:"-"`
	SlideVY  float64 `json:"-"`
	SlideDmg int     `json:"-"`
	// A foe Eevee slapped down with Pounce: it lands in a burst of water (ArcWater), made by slot ArcBy-1.
	ArcWater bool    `json:"-"`
	ArcHang  float64 `json:"-"` // seconds the kicked foe still floats at the top of its flight
	ArcBy    int     `json:"-"`
	// The tail whip's wind-up: seconds left (0 = not winding up), and the aim it was started with (unit vector), which
	// is also where the warning fan is drawn.
	TailT float64 `json:"tlt"`
	TailX float64 `json:"tlx"`
	TailY float64 `json:"tly"`
	// Jigglypuff's combo (main skill): seconds until the swing in progress lands (rooted), how long the hand stays down for the page, the cooldown, the aim fixed when the swing started (unit vector, where the
	// warning fan is drawn), the swing's index in the chain, whether a chain is running and whether it is the air one, the seconds of its window left, a press waiting for the swing to land, and the key as of last tick.
	// Pikachu's tail chain (see pikachu.go): seconds of the cut in progress (rooted), which cut it is, the cooldown, the aim of the cut, the seconds left
	// to press the next; the foes the air chain holds level with it (TcLift higher); and its jump.
	SpinT      float64           `json:"spt,omitempty"` // Spin (pikachu_spin.go): the seconds of it (or of the rolls in the air) left
	SpinAir    bool              `json:"spa,omitempty"`
	SpinZ0     float64           `json:"-"`             // the height the air form started down from
	PkWindT    float64           `json:"pwt,omitempty"` // Gigantamax Pikachu gathering for its bounces
	SpinCD     float64           `json:"spcd"`
	SpinCDMax  float64           `json:"spmax,omitempty"` // the cooldown the last spin started with (ground or air)
	SpinHeld   bool              `json:"-"`
	SpinHit    [maxSlots]float64 `json:"-"` // until the spin may strike each foe again
	TcT        float64           `json:"tct,omitempty"`
	TcN        int               `json:"tcn,omitempty"`
	TcCD       float64           `json:"tccd"`
	TcX        float64           `json:"tcx,omitempty"`
	TcY        float64           `json:"tcy,omitempty"`
	TcWin      float64           `json:"tcw,omitempty"`
	TcChain    bool              `json:"tcc,omitempty"`
	TcAir      bool              `json:"tca,omitempty"`
	TcQ        bool              `json:"-"`
	TcHeld     bool              `json:"-"`
	TcHold     [maxSlots]bool    `json:"-"`
	TcLift     float64           `json:"-"`
	PkJumpCD   float64           `json:"pkjcd"`
	PkJumpHeld bool              `json:"-"`
	PkAir      bool              `json:"pka,omitempty"`
	SlapT      float64           `json:"slt"`
	SlapRecT   float64           `json:"slr"`
	SlapCD     float64           `json:"slcd"`
	SlapX      float64           `json:"slx"`
	SlapY      float64           `json:"sly"`
	SlapN      int               `json:"jpn"`
	JpPose     int               `json:"jpp"` // for the page, while SlapRecT runs: what it just did (0 a blow of the right hand, 1 a stomp, 2 a kick, 3 a blow of the left hand)
	SlapChain  bool              `json:"jpc"` // for the page: a chain is running (the pips under it)
	SlapAir    bool              `json:"jpa"`
	SlapWin    float64           `json:"jpw"` // seconds of its window left
	SlapQ      bool              `json:"-"`
	SlapHeld   bool              `json:"-"`
	// Its roll kick (second skill): seconds of the roll left, the cooldown, the unit direction, the key as of last tick; and its own flight in the air (JpFly, with its drift) after a kick or a stomp.
	RollT    float64 `json:"rlt"`
	RollCD   float64 `json:"rlcd"`
	RollX    float64 `json:"rlx"`
	RollY    float64 `json:"rly"`
	RollHeld bool    `json:"-"`
	// Jump: the cooldown, the key as of last tick; whether it is in the jump of it (and the gravity of that jump), and whether it has stomped a foe on the way down. And what Sing's notes did to this player: marks over its head (they run out MarkT seconds after the last), and how long it has left asleep.
	JumpSkillCD float64 `json:"jscd"`
	JumpHeld    bool    `json:"-"`
	JpJump      bool    `json:"-"`
	JpArmed     bool    `json:"jpj,omitempty"` // the jump was cast in the air: only that one stomps and hurts (the page glitters round it)
	ArcFx       bool    `json:"-"`             // this ball was driven down by a Jump: when it hits the floor the page makes a fuss (event jslam, R = ArcFxR: jump.catch_radius, which sizes the burst)
	ArcFxR      float64 `json:"-"`
	JpG         float64 `json:"-"`
	JpStomped   bool    `json:"-"`
	Marks       int     `json:"smk,omitempty"`
	MarkT       float64 `json:"-"`
	DozeT       float64 `json:"doz,omitempty"`
	JpFly       bool    `json:"-"`
	// the step forward after a ground blow: the distance still to go, along (StepDX, StepDY), at StepV per second.
	StepLeft, StepV, StepDX, StepDY float64 `json:"-"`
	JpVX                            float64 `json:"-"`
	JpVY                            float64 `json:"-"`
	// A body Jigglypuff stomped or kicked is a ball while ArcOn (Held, flown by stepArcs): its drift, the height it will bounce to when it lands (0 = none) and how far it drifts then, along (ArcDX, ArcDY).
	ArcG      float64 `json:"-"` // the gravity this ball flies under (0 = jigglypuff.gravity): a foe its roll kicked falls under its self_gravity; below 0, it goes down in a straight line and only then falls under |ArcG|
	ArcOn     bool    `json:"arc"`
	ArcFree   bool    `json:"-"` // the arc leaves it free to act in the air (Rockfall's free_in_air): not Held, only the flight is kept
	ArcVX     float64 `json:"-"`
	ArcVY     float64 `json:"-"`
	ArcBounce float64 `json:"-"`
	ArcDist   float64 `json:"-"`
	ArcDX     float64 `json:"-"`
	ArcDY     float64 `json:"-"`
	// StunT is seconds left stunned (by the tail whip): like being frozen, it can neither move nor act.
	StunT float64 `json:"sn"`

	// Machamp. Tree slam: its phase (treeNone, treeJump, treeSmash), the seconds left in it, the way it was started
	// (unit vector; the tree is smashed down along it) and the cooldown. Comet Punch: seconds of flurry left, how many
	// fists have been thrown, and the cooldown. Rock Tomb: seconds of the jump left, and the cooldown.
	TreePhase int     `json:"trp"`
	TreeT     float64 `json:"trt"`
	TreeX     float64 `json:"trx"`
	TreeY     float64 `json:"try"`
	TreeCD    float64 `json:"trcd"`
	CometT    float64 `json:"cpt"`
	CometN    int     `json:"-"`
	CometCD   float64 `json:"cpcd"`
	// Ash's volley of punches (see CometPunchV2Cfg): seconds until the punch in progress lands (rooted), how long the fist stays out for the page, the cooldown, the index of the punch in its volley,
	// the unit direction it was thrown, how many volleys of his have hit (until the Burst Punch), and the bookkeeping: punches still to throw after this one, whether this volley has hit anyone,
	// whether it is the one the Burst Punch follows, the Burst Punch waiting to start, and the key as of last tick.
	CvT       float64 `json:"cvt"`
	CvRecT    float64 `json:"cvr"`
	CvCD      float64 `json:"cvcd"`
	CvN       int     `json:"cvn"`
	CvX       float64 `json:"cvx"`
	CvY       float64 `json:"cvy"`
	CvLevel   int     `json:"cvl"`
	CvLeft    int     `json:"-"`
	CvHit     bool    `json:"-"`
	CvFinal   bool    `json:"-"`
	BurstQ    bool    `json:"-"`
	CvHeld    bool    `json:"-"`
	RockT     float64 `json:"rkt"`
	RockPh    int     `json:"rkp"` // the Rock Tomb: 1 aiming the ring, 2 jumping to it
	RockZX    float64 `json:"rkx"` // where the ring is
	RockZY    float64 `json:"rky"`
	RockMoved bool    `json:"-"`
	RockPad   bool    `json:"-"` // the ring is steered with the phone's own button: letting it go casts
	RockWait  float64 `json:"-"` // seconds the ball still waits, ring fixed, before it jumps (rock_tomb.jump_delay)
	RockDur   float64 `json:"-"`
	RockX0    float64 `json:"-"`
	RockY0    float64 `json:"-"`
	// Megaton Punch (Ash): it leaps first, then gathers: seconds of the charge left, the unit direction it was locked on as it began, and the cooldown.
	MegaT  float64 `json:"mgt"`
	MegaJT float64 `json:"-"` // seconds of the jump before the charge left
	MegaJX float64 `json:"-"` // the unit direction it leaps along
	MegaJY float64 `json:"-"`
	MegaX  float64 `json:"mgx"`
	MegaY  float64 `json:"mgy"`
	MegaCD float64 `json:"mgcd"`
	RockCD float64 `json:"rkcd"`
	// Golem: the Roll (seconds left, the unit direction it rolls along, the foes it has hurt on this roll (a bit each) and the cooldown) and the Rock Slide cooldown. Its Rock Tomb is RockT/RockCD.
	GolRollT     float64           `json:"gort"`
	GolRollX     float64           `json:"gorx"`
	GolRollY     float64           `json:"gory"`
	GolRollHit   [maxSlots]float64 `json:"-"`
	GolRollCD    float64           `json:"gorcd"`
	SlideCD      float64           `json:"rscd"`
	SlideChargeT float64           `json:"slc"` // seconds left of the Rock Slide boulder spinning over the Golem's head
	FallN        int               `json:"rfn"` // Rockfall (its ultimate): which bounce it is in (1..5), 0 when it is not bouncing
	FallT        float64           `json:"-"`   // seconds left of that bounce
	// High Jump Kick (Machamp): its phase (kickNone, kickSlide, kickFly), the seconds of the slide left, the unit direction it is going
	// along, how far the kick has flown and the cooldown.
	KickPhase int     `json:"kkp"`
	KickT     float64 `json:"kkt"`
	KickX     float64 `json:"kkx"`
	KickY     float64 `json:"kky"`
	KickD     float64 `json:"-"`
	KickCD    float64 `json:"kkcd"`
	// Uppercut (Machamp): its phase (upNone, upSlide, upWait, upRush), the seconds of the slide or the wait left, the unit direction it is going along, how far
	// the rush has gone and the cooldown.
	UpPhase int     `json:"upp"`
	UpT     float64 `json:"-"`
	UpX     float64 `json:"upx"`
	UpY     float64 `json:"upy"`
	UpD     float64 `json:"-"`
	UpCD    float64 `json:"ucd"`
	// Gigantamax (Machamp's ultimate): the seconds it has left as the Gigantamax Machamp (0: it is not).
	GmaxT float64 `json:"gmt"`
	// Lightning Punch (the Gigantamax Machamp's Kick): the seconds of the gathering left, the unit direction the fist is aimed along (it follows the foe) and the cooldown.
	LpT  float64 `json:"lpt"`
	LpX  float64 `json:"lpx"`
	LpY  float64 `json:"lpy"`
	LpCD float64 `json:"lpcd"`
	// Burst Punch (the Gigantamax Machamp's main button): the seconds of the gathering left, the unit direction the fist is aimed along (it follows the foe) and the cooldown.
	BpS      float64 `json:"bps"` // the seconds of the slide before it left, and the unit direction it goes along
	BpSX     float64 `json:"bsx"`
	BpSY     float64 `json:"bsy"`
	BpT      float64 `json:"bpt"`
	BpX      float64 `json:"bpx"`
	BpCharge float64 `json:"bpch"` // the gathering this Burst Punch takes (its charge_duration less what the combo punches took off)
	BpCount  int     `json:"-"`
	BpD      float64 `json:"bpd"` // how far ahead the fist will come out: on the foe, or `distance` if it is further
	BpY      float64 `json:"bpy"`
	BpCD     float64 `json:"bpcd"`
	// Gengar: seconds left under the ground (the shadow shows), the three cooldowns, and how much longer it cannot start a skill
	// (an opponent's shadow is on it).
	SneakT           float64 `json:"gnt"`
	SneakCD          float64 `json:"gncd"`
	GFireCD          float64 `json:"gfcd"`
	SBallCD          float64 `json:"sbcd"`
	SBallT           float64 `json:"sbt"` // charge mode: the charge time left (0 = not charging); the aim is AimX/AimY
	SBallDX, SBallDY float64 `json:"-"`   // the direction chosen at the cast
	SBallLock        bool    `json:"-"`
	SilentT          float64 `json:"sil"`
	// The Gigantamax Gengar's Lick (the main button): its phase (lickNone..), the seconds the timed ones have left, the unit direction the tongue goes along (it follows the foe while it gathers), how long it is out
	// now, the foe it holds (slot + 1) and the cooldown; and the Devour (K): the seconds of its pull and of its silence left, and the cooldown.
	LickPhase  int     `json:"lkp"`
	LickT      float64 `json:"lkt"`
	LickX      float64 `json:"lkx"`
	LickY      float64 `json:"lky"`
	LickD      float64 `json:"lkd"`
	LickPrey   int     `json:"-"`
	LickCD     float64 `json:"lkcd"`
	DevourT    float64 `json:"dvt"`
	DevourSilT float64 `json:"dvs"`
	DevourCD   float64 `json:"dvcd"`
	// Snorlax's Sleep: the seconds of sleep left (0: awake), and the part of an HP the healing has not yet given.
	SleepT   float64 `json:"slp"`
	SleepAcc float64 `json:"-"`
	// The part of an HP the lava has not yet taken.
	LavaAcc float64 `json:"-"`
}

// Leaf Slash phases.
const (
	leafNone = iota
	leafHop
	leafSlash
)

// Seismic Toss phases.
const (
	tossNone = iota
	tossDash
	tossRise
	tossFall
)

// The two kinds of projectile. Both live in Game.Balls and are hurt by the same skills; a fire ball is
// Charizard's and a plain Ball is Pichu's Electro Ball.
const (
	ballElectro   = 0
	ballFire      = 1
	ballLeaf      = 2  // Chikorita's Razor Leaf
	ballPillar    = 3  // Vulpix's ice pillar: it stands where it rose, blocks the other player and is worn down like a projectile
	ballArrow     = 4  // Rowlet's arrow: it hurts and slows what it touches
	ballTornado   = 5  // Rowlet's tornado: it chases the opponent, carries it up and lets it fall; it is worn down like a projectile
	ballStone     = 6  // Machamp's rock: it stands where it rose, blocks the other player and is worn down like a projectile (a pillar's way)
	ballFist      = 7  // one of Machamp's Comet Punch fists: it hangs where it appeared, hits the opponent it touches once and has HP like a fire ball
	ballGhost     = 8  // one of Gengar's Ghost Fire flames: it flies out, comes back to Gengar and hurts the opponent once; it has HP like a fire ball
	ballSlash     = 10 // one of Rowlet's air slashes (thrown during the Air Slash drift): it flies straight at the foe it was thrown at, hurts what it touches and is spent
	ballGiantHead = 12 // the thick vine that runs underground after the foe in Chikorita's Giant Vines (it has no HP and nothing touches it)
	ballGiantVine = 13 // one of the giant vines of that skill (waiting underground, standing up, coming down, or lying there); HP 0, so no projectile meets it
	ballVolt      = 11 // one of Pichu's Thousand Volt bolts: it flies out, chases the foe, pushes it back and explodes when its time is up; it has HP like a fire ball
	ballFirebird  = 14 // the Gigantamax Charizard's bird of fire (Inferno): it grows in the sky above it, then dives at the foe and bursts where it lands; HP 0, so no projectile meets it
	ballNote      = 15 // one of Jigglypuff's music notes (Sing): it flies out, then chases the nearest foe; touching it only puts a mark over its head; it has HP like a fire ball
	ballClone     = 16 // one of Greninja's clones: it stands still, has HP and a life time, and is thrown with when Greninja throws
	ballWater     = 17 // one of Greninja's water shurikens: it flies straight at the foe, hurts what it touches and is spent
	ballGiantStar = 18 // Greninja's giant water shuriken (its ultimate): it flies on, spinning, and bursts where it is stopped, pushing the foe back
	ballBubble    = 19 // one of Magikarp's bubbles (Bubble Beam): it flies like a fire ball, then slows and drifts up and pops, knocking back what is near; it has HP like a fire ball
	ballRock      = 20 // a rock of the court itself (terrain.rock): no owner, blocks everybody and everything, and is worn down by every skill that wears projectiles down
	ballPhoton    = 21 // Mew's Photon Geyser
	ballShade     = 22 // one of the black balls Mew's Teleport brings out
	ballOrb       = 23 // one of Mew's pink orbs (Ball.Phase: scattering, lying, recalled)
	ballShadow    = 9  // Gengar's Shadow Ball in charge mode: it flies straight like the Electro Ball, bursts where it is stopped and drags the opponent in; it has HP
)

// Ball is a flying projectile: an Electro Ball flies straight until it explodes, a fire ball until it
// touches the opponent, runs out of range or HP, or reaches a wall.
type Ball struct {
	K         int             `json:"k,omitempty"`  // ballElectro | ballFire | ballLeaf
	Owner     int             `json:"-"`            // the slot that threw it; the other slot is its target
	Side      int             `json:"sd,omitempty"` // a fist or a stone: its owner's slot + 1, for the page to tell Ash's from Machamp's
	Left      float64         `json:"lt,omitempty"` // fire ball: range left (the page colours the flame by it)
	X         float64         `json:"x"`
	Y         float64         `json:"y"`
	DX        float64         `json:"dx,omitempty"` // unit direction
	DY        float64         `json:"dy,omitempty"`
	Delay     float64         `json:"dl,omitempty"`  // leaf: seconds before it shoots; giant vine: seconds before it comes out (the page spreads the earth out to its place by this, not by its own clock)
	Aimed     bool            `json:"-"`             // leaf: thrown the way it was aimed by hand (DX, DY), not at a foe
	Chase     bool            `json:"-"`             // giant vine head, bird of fire: aimed at a spot by hand (Aimed), but only as its start: it then hunts the foe (禁用自動攻擊)
	Wait      bool            `json:"w,omitempty"`   // leaf: still hanging around Chikorita
	Black     bool            `json:"blk,omitempty"` // a Mew orb that is a black ball: Mew's next Teleport sends it off
	Arc       *orbPath        `json:"-"`             // a Mew orb on Psystrike's half circle (never changed once thrown)
	HP        int             `json:"hp"`
	LastSweep int             `json:"-"`            // the Hyper Beam sweep that last hit it
	HitCD     float64         `json:"-"`            // until the beam may hit it again (hyper_beam.hit_interval)
	LastPunch int             `json:"-"`            // the Ice Punch that last hit it
	X0, Y0    float64         `json:"-"`            // where it was at the start of this step, for the projectile clash
	Life      float64         `json:"lf,omitempty"` // pillar: seconds before it melts; tornado: seconds before it is gone (once it holds someone, the spin time left)
	Caught    bool            `json:"cg,omitempty"` // tornado: it holds the opponent
	GrindCD   float64         `json:"-"`            // pillar: until a tornado may wear it down again (spin_interval)
	Carried   bool            `json:"-"`            // pillar: a tornado holds it up
	Z         float64         `json:"z,omitempty"`  // pillar: height above the ground while a tornado carries it
	Back      bool            `json:"bk,omitempty"` // ghost fire: it has flown out and is coming back to its owner
	Hit       bool            `json:"-"`            // ghost fire: it has hurt the opponent already
	FoeCD     float64         `json:"-"`            // ghost fire: until it may hurt the opponent again (rehit_interval)
	Phase     int             `json:"ph,omitempty"` // giant vine: vineWait, vineUp, vineSwing or vineLie; its Life is the time left in it (Delay while it waits)
	Strikes   *[maxSlots]int  `json:"-"`            // giant vine: how many vines of its cast have hit each foe (shared by the vines of one cast)
	Idx       int             `json:"ix,omitempty"` // thousand volt: which bolt of the cast it is (the client colours it by this)
	AnchorX   float64         `json:"ax,omitempty"` // thousand volt: where it finished flying out, which the line to its Pichu runs through
	AnchorY   float64         `json:"ay,omitempty"`
	Hits      int             `json:"-"`            // thousand volt: how many times it has touched a foe or a pillar, stone or rock of theirs
	SpinCD    float64         `json:"-"`            // until Pikachu's spin may strike it again
	SolidCD   float64         `json:"-"`            // thousand volt: until it may wear down a pillar, stone or rock again (rehit_interval); a solid: until a beam may hurt it again
	LastAtk   int             `json:"-"`            // a solid: the last one-shot attack (Game.newAttack) that hurt it
	SolidHit  bool            `json:"-"`            // thousand volt: it has touched one already (with rehit_interval 0 that is the only time)
	Burst     *[maxSlots]bool `json:"-"`            // thousand volt: the foes the explosions of its cast have hurt already (shared by the bolts of one cast)
	Prey      int             `json:"-"`            // tornado: the slot it holds plus one (0: not recorded, whichever foe it is holding)
	Still     bool            `json:"-"`            // tornado: it stands where it is (Brave Bird's), it does not chase
	Spin      *spinParams     `json:"-"`            // tornado: what it does to whoever it holds, where that is not rowlet.tornado (Brave Bird's)
	Rad       float64         `json:"r,omitempty"`  // tornado: its own reach where it is not rowlet.tornado.radius (Brave Bird's)
	Scale     float64         `json:"sc,omitempty"` // tornado: how many times bigger than its reach it is drawn (with Rad)
	BaseX     float64         `json:"-"`            // music note: where its straight path has got to (it weaves about that, see sing.sway_width), and how far it has gone along it
	BaseY     float64         `json:"-"`
	Travel    float64         `json:"-"`
	Clone     bool            `json:"-"`            // water shuriken, giant shuriken: a clone threw it (its damage is the clone_ one)
	Ult       bool            `json:"ug,omitempty"` // fire ball: a Gigantamax Charizard breathed it, so it keeps charizard.gigantamax.fire_breath's numbers and its damage is the ultimate's even after the change back
}

// Frost is a patch of Vulpix's frost on the ground: whoever stands on it walks faster (the owner) or slower.
// FireZone is ground set alight by a Seismic Toss: whoever stands in it (and is not the owner) is burned every so often.
type FireZone struct {
	Owner int     `json:"o"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	R     float64 `json:"r"`
	Left  float64 `json:"l"`             // seconds before it burns out
	HitCD float64 `json:"-"`             // until it may burn the opponent again
	Ult   bool    `json:"ug,omitempty"`  // a Gigantamax Charizard lit it: it burns by charizard.gigantamax.seismic_toss's numbers and its damage is the ultimate's
	Inf   bool    `json:"inf,omitempty"` // ... or by charizard.gigantamax.inferno's, when the bird of fire lit it
}

type Frost struct {
	Owner int     `json:"o"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Left  float64 `json:"l"`           // seconds before it melts
	R     float64 `json:"r,omitempty"` // how wide it is; 0 = the trail's width, frost_field.radius
}

// Event is a one-shot effect the client plays (ring, screen shake).
type Event struct {
	L  float64 `json:"l,omitempty"` // how far the attacker was carried forward with its blow (the Megaton Punch)
	S  int     `json:"s,omitempty"` // the slot of whoever made it, where the effect has to follow them (the Megaton Punch's ball)
	T  string  `json:"t"`           // "slam" | "leaf" | "thunder" | "skybolt" | "explode" | "freeze" | "paralyze" | "storm" | "iceburst" | "wave" | "tail" | "evolve"
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	Z  float64 `json:"z,omitempty"`  // how high above the ground, where that matters (a Burst Punch's explosions are in the air)
	I  float64 `json:"i,omitempty"`  // a time between things, in seconds (an earthquake's shocks)
	R  float64 `json:"r,omitempty"`  // slam reach, so the effect can match it
	DX float64 `json:"dx,omitempty"` // a direction (the tail whip's)
	DY float64 `json:"dy,omitempty"`
	K  int     `json:"k,omitempty"` // the kind that made it, where that changes how it looks (the tree slam: Ash's or Machamp's)
}

// The view a room was opened from decides its court.
const (
	modeMobile = "mobile"
	modeWeb    = "web"
)

// maxSlots is the most characters a game holds: a 3v3.
const maxSlots = 6

type Game struct {
	mode     string         // the view the court was laid out for
	bot      [maxSlots]bool // the slots a computer plays (the rooms set it every tick): 禁用自動攻擊 (Config.ManualAim) never touches them
	atkSeq   int            // the last number newAttack gave
	inShards bool           // stepShards is running: its shards hurt no shard
	ultNow   bool           // the damage being dealt is an ultimate's (ultimateDamage)
	ultLost  [maxSlots]int  // per slot, the HP it lost this tick to ultimates
	hpAdj    [maxSlots]int  // per slot, the HP this tick's change of form added or took away (rescaleHP)
	gmaxCfg  *BrawlerCfg    // Machamp's numbers as the Gigantamax Machamp, built when first needed (brawlerP)
	cfg      Config
	court    CourtSize
	P        []Player // slots 0 and 1 are the duel; in a 2v2 slots 2 and 3 join them, so a slot's side is its number mod 2
	Balls    []Ball
	Frost    []Frost
	Terrain  *Terrain       // this round's lava and pools (the rocks are balls); nil when there are none
	Fires    []FireZone     // the ground the Seismic Toss set alight
	Shards   []rockShard    // the stone shards a Rock Slide boulder sent out
	Rocks    []rockBall     // Rock Slide boulders in the air
	UltUsed  [maxSlots]bool // slots whose character has used its ultimate (a Z skill or a Gigantamax) since it came out: it has only the one, so its charge does not fill again
	Icicles  []icicle       // Glaciate's icicles on their way down
	Casts    []glaciateCast // Glaciates still calling icicles
	Sands    []sandWave     // Sand-Attack's fans, waiting to leave or running out
	Stars    []starCast     // Swift Stars still calling their stars (the stars on their way down are in Icicles)
	Quakes   []quake        // the earthquakes Snorlax's landings left, still shaking
	Showers  []*shower      // the Gigantamax Charizard\'s Meteor Showers still falling
	Whirls   []whirlpool    // the Rain Whirlpools Gyarados opened, still dragging and biting
	Bursts   []burstCast    // the Burst Punches that have come out and are still letting off explosions
	Wells    []pullWell     // where Shadow Balls burst and are still dragging the opponent in
	rng      *rand.Rand     // the fire's random spread; tests replace it
	// Ease is each player's handicap in percent (a multiple of easeStep, at most easeMax): its HP, its walking
	// speed and the damage it deals are cut by that much. It survives Reset. Only slots 0 and 1 have one; a teammate has none.
	Ease [2]int
	// Boost is extra HP in percent of a character's own (at most boostMax), chosen in the lobby of a solo squad for the one person; it
	// survives Reset like Ease.
	Boost [maxSlots]int
}

const (
	boostMax = 300 // a solo squad's HP bonus goes up to quadrupling it
	easeStep = 10
	easeMax  = 90 // 100 would leave nothing to fight with
)

// validEase is whether pct is a handicap a player may choose.
func validEase(pct int) bool { return pct >= 0 && pct <= easeMax && pct%easeStep == 0 }

// maxHP is slot i's full HP, handicap included (at least 1).
func (g *Game) maxHP(i int) int {
	base := g.cfg.maxHPOf(g.P[i].Kind)
	if gm, ok := g.cfg.gigantamaxOf(g.P[i].Kind); ok && g.P[i].gigantamax() {
		base = gm.MaxHP
	}
	return max(1, base*(100-g.ease(i)+g.Boost[i])/100)
}

// ease is slot i's handicap in percent.
func (g *Game) ease(i int) int {
	if i < len(g.Ease) {
		return g.Ease[i]
	}
	return 0
}

// side is which team slot i fights for: 0 (the left) or 1 (the right). Teammates never hurt one another.
func (g *Game) side(i int) int { return i % 2 }

// foes are the slots slot i's skills may hurt: the other side's characters still standing. In a duel the opponent is always
// one, even on the tick it falls, because the round only ends after the tick.
func (g *Game) foes(i int) []int {
	var out []int
	for j := range g.P {
		if g.side(j) != g.side(i) && (len(g.P) == 2 || g.P[j].HP > 0) {
			out = append(out, j)
		}
	}
	return out
}

// nearestFoe is the foe of slot i closest to it, the one its aimed skills turn to. With nobody left standing it is the
// closest of the other side anyway, so the answer is always a slot.
func (g *Game) nearestFoe(i int) int {
	best, bd := -1, math.Inf(1)
	for pass := 0; pass < 2 && best < 0; pass++ {
		for j := range g.P {
			if g.side(j) == g.side(i) || (pass == 0 && len(g.P) > 2 && g.P[j].HP <= 0) {
				continue
			}
			if d := dist(&g.P[i], &g.P[j]); d < bd {
				best, bd = j, d
			}
		}
	}
	return best
}

func NewGame(cfg Config) *Game { return NewGameFor(cfg, modeWeb) }

func NewGameFor(cfg Config, mode string) *Game { return NewTeamGame(cfg, mode, 2) }

// NewTeamGame opens a game of n characters (2 for a duel, 4 for a 2v2, 6 for a 3v3), the first two being the duel's.
func NewTeamGame(cfg Config, mode string, n int) *Game {
	g := &Game{cfg: cfg, court: cfg.courtFor(mode), mode: mode, rng: rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1)), P: make([]Player, n)}
	for i := range g.P {
		g.P[i].Kind = []int{pichu, snorlax}[i%2]
	}
	g.Reset()
	return g
}

// SetKinds picks the characters of slots 0 and 1 and starts a fresh round.
func (g *Game) SetKinds(a, b int) {
	g.P[0].Kind, g.P[1].Kind = a, b
	g.Reset()
}

// Reset starts a round over with the same characters: 400 apart, centred in the arena.
func (g *Game) Reset() {
	for i := range g.P {
		if g.P[i].Kind == gyarados {
			g.P[i].Kind = magikarp // a new round starts from the beginning
		}
	}
	for i := range g.P { // the sides face each other across the middle; in a 2v2 each side's pair stands apart along its line
		x, y, fx := g.spawnAt(i)
		g.P[i] = Player{Kind: g.P[i].Kind, X: x, Y: y, FX: fx, AimX: float64(fx), SeenX: x, SeenY: y}
		g.P[i].HP = g.maxHP(i) // after the swap: a Gigantamax form of the round before (GmaxT) must not set the maximum
	}
	g.Balls, g.Frost, g.Fires, g.Shards, g.Rocks, g.Wells, g.Icicles, g.Casts, g.Bursts, g.Quakes, g.Whirls, g.Stars, g.Sands = nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
	g.Showers = nil
	g.layTerrain()
	g.UltUsed = [maxSlots]bool{} // a new round, a new match: everyone has their ultimate again (a team match gives it back only to whoever is new, see nextRound)
	for i := range g.P {
		if g.P[i].Kind == rowlet {
			g.P[i].Z = g.cfg.Rowlet.FlyHigh // it is always in the air
		}
		if g.P[i].Kind == mew {
			g.P[i].Z = g.cfg.Mew.FlyHigh // so is Mew
		}
	}
}

// touchedFoe is the first foe of slot owner for which touches holds (it is given the foe and the radius of its body), and
// whether there was one. A skill that hurts the foe it reaches asks this, so it never needs to know how many foes there are.
func (g *Game) touchedFoe(owner int, touches func(f *Player, rad float64) bool) (*Player, bool) {
	for _, j := range g.foes(owner) {
		if f := &g.P[j]; touches(f, g.radius(j)) {
			return f, true
		}
	}
	return nil, false
}

// slotOf is the slot a player of this game stands in.
func (g *Game) slotOf(p *Player) int {
	for j := range g.P {
		if &g.P[j] == p {
			return j
		}
	}
	return -1
}

// foeNearTo is the foe of slot owner nearest to the point (x, y): what a thing that chases (a tornado, a leaf) goes for.
func (g *Game) foeNearTo(owner int, x, y float64) *Player {
	best, bd := &g.P[g.nearestFoe(owner)], math.Inf(1)
	for _, j := range g.foes(owner) {
		if d := math.Hypot(g.P[j].X-x, g.P[j].Y-y); d < bd {
			best, bd = &g.P[j], d
		}
	}
	return best
}

// Winner returns the side that has won (0 or 1), or -1 while both still have someone standing. A side is out when all its
// characters have fallen.
func (g *Game) Winner() int {
	var left [2]int
	for i := range g.P {
		if g.P[i].HP > 0 {
			left[g.side(i)]++
		}
	}
	switch {
	case left[0] == 0 && left[1] == 0:
		return 0 // simultaneous KO: arbitrary but deterministic
	case left[0] == 0:
		return 1
	case left[1] == 0:
		return 0
	}
	return -1
}

// radius is how big a character's body is: a skill hits when its area touches the body.
func (g *Game) radius(i int) float64 { return g.bodyRadius(&g.P[i]) }

// bodyRadius is how big p's body is (the Gigantamax Machamp's or Charizard's own while it lasts), walkSpeedOf how fast it walks.
func (g *Game) bodyRadius(p *Player) float64 {
	if gm, ok := g.cfg.gigantamaxOf(p.Kind); ok && p.gigantamax() {
		return gm.Radius
	}
	return g.cfg.radiusOf(p.Kind)
}

// paralyze applies the one paralysis (top-level `paralyze` config) to p: slowed 100% at first, recovering
// linearly to full walking speed over recovery_time seconds; skills still cast normally. Re-paralyzing
// refreshes the timer back to full. recovery_time 0 = no paralysis.
func (g *Game) paralyze(p *Player) { g.paralyzeFor(p, g.cfg.Paralyze.RecoveryTime) }

// paralyzeFor is paralyze with its own recovery time (Eevee's first three blows only stun the walk for a blink).
func (g *Game) paralyzeFor(p *Player, dur float64) {
	if dur > 0 {
		p.ParalyzeT, p.ParalyzeMax = dur, dur
	}
}

// paralyzeFactor is the share of walking speed paralysis leaves p now: 0 the moment it lands, 1 once recovered.
func (g *Game) paralyzeFactor(p *Player) float64 {
	if p.ParalyzeT <= 0 {
		return 1
	}
	max := p.ParalyzeMax
	if max <= 0 {
		max = g.cfg.Paralyze.RecoveryTime
	}
	if max <= 0 {
		return 1
	}
	f := 1 - p.ParalyzeT/max
	if f < 0 {
		return 0
	}
	return f
}

func (g *Game) walkSpeedOf(p *Player) float64 {
	if gm, ok := g.cfg.gigantamaxOf(p.Kind); ok && p.gigantamax() {
		return gm.WalkSpeed
	}
	return g.cfg.walkSpeedOf(p.Kind)
}

// ballRadius and ballMass are the size and weight of a projectile, which depend on whose it is.
func (g *Game) ballRadius(b *Ball) float64 {
	switch b.K {
	case ballFire:
		return g.fireBreathOf(b.Ult).Radius
	case ballBubble:
		return g.cfg.Magikarp.BubbleBeam.Radius
	case ballFirebird:
		return g.cfg.Charizard.Gigantamax.Inferno.Radius
	case ballLeaf:
		return g.cfg.Chikorita.RazorLeaf.Radius
	case ballPhoton:
		return g.cfg.Mew.Photon.Radius
	case ballShade:
		return g.cfg.Mew.Teleport.Radius
	case ballOrb:
		return g.cfg.Mew.Orb.Radius
	case ballPillar:
		if b.Rad > 0 { // one of Glaciate's icicles has its own
			return b.Rad
		}
		return g.cfg.Vulpix.FreezeBeam.PillarRadius
	case ballStone:
		return g.cfg.Golem.RockTomb.StoneRadius
	case ballRock:
		if b.Rad > 0 { // this round's rocks may be sized by their scenario
			return b.Rad
		}
		return g.cfg.Terrain.Rock.Radius
	case ballFist:
		return g.brawler(b.Owner).CometPunch.Radius
	case ballGhost:
		return g.ghostFireOf(b.Ult).Radius
	case ballNote:
		return g.cfg.Jigglypuff.Sing.Radius
	case ballVolt:
		return g.cfg.Pichu.ThousandVolt.Radius
	case ballShadow:
		return g.cfg.Gengar.ShadowBall.Radius
	case ballClone:
		return g.cfg.Greninja.Radius
	case ballWater:
		return g.cfg.Greninja.Shuriken.Radius
	case ballGiantStar:
		return g.cfg.Greninja.GiantShuriken.Radius
	case ballArrow:
		return g.cfg.Rowlet.Arrows.Radius
	case ballSlash:
		return g.cfg.Rowlet.Tailwind.Slash.Radius
	case ballTornado:
		return g.tornadoRadius(b)
	}
	return g.cfg.Pichu.ElectroBall.Radius
}

func (g *Game) ballMass(b *Ball) float64 {
	switch b.K {
	case ballFire:
		return g.fireBreathOf(b.Ult).Mass
	case ballBubble:
		return g.cfg.Magikarp.BubbleBeam.Mass
	case ballFirebird:
		return g.cfg.Charizard.SeismicToss.Mass // heavy: a beam hardly moves it
	case ballLeaf:
		return g.cfg.Chikorita.RazorLeaf.Mass
	case ballPhoton:
		return g.cfg.Mew.Photon.Mass
	case ballShade:
		return g.cfg.Mew.Teleport.Mass
	case ballOrb:
		return g.cfg.Mew.Orb.Mass
	case ballPillar, ballStone, ballRock:
		return pillarMass // a beam or a punch does not push it
	case ballFist:
		return g.brawler(b.Owner).CometPunch.Mass
	case ballGhost:
		return g.ghostFireOf(b.Ult).Mass
	case ballNote:
		return g.cfg.Jigglypuff.Sing.Mass
	case ballVolt:
		return g.cfg.Pichu.ThousandVolt.Mass
	case ballShadow:
		return g.cfg.Gengar.ShadowBall.Mass
	case ballClone:
		return pillarMass // a beam hardly moves a clone: it stands where it was left
	case ballWater:
		return g.cfg.Greninja.Shuriken.Mass
	case ballGiantStar:
		return g.cfg.Greninja.GiantShuriken.Mass
	case ballTornado:
		return g.cfg.Rowlet.Tornado.Mass
	case ballArrow:
		return g.cfg.Rowlet.Arrows.Mass
	case ballSlash:
		return g.cfg.Rowlet.Tailwind.Slash.Mass
	}
	return g.cfg.Pichu.ElectroBall.Mass
}

// knockBack pushes target d units straight away from (sx, sy), stopping at the walls. Standing exactly
// on it there is no "away", so it goes along (fx, fy).
func (g *Game) knockBack(sx, sy float64, target *Player, d, fx, fy float64) {
	dx, dy := target.X-sx, target.Y-sy
	n := math.Hypot(dx, dy)
	if n < 1e-9 {
		dx, dy, n = fx, fy, math.Hypot(fx, fy)
	}
	if n < 1e-9 {
		return
	}
	target.X, target.Y = g.bounceIn(target.X+dx/n*d, target.Y+dy/n*d)
}

// bounceIn folds a point that a push carried past the walls back into the court: whatever distance is left
// after the wall comes back the other way (pushed 100 with the wall 70 away ends 30 back from the wall).
func (g *Game) bounceIn(x, y float64) (float64, float64) {
	fold := func(v, max float64) float64 {
		if max <= 0 {
			return 0
		}
		v = math.Mod(v, 2*max)
		if v < 0 {
			v += 2 * max
		}
		if v > max {
			v = 2*max - v
		}
		return v
	}
	return fold(x, g.court.Length), fold(y, g.court.Width)
}

// The beam's hit cooldown counts down in whole ticks, so an interval would round up to the next tick
// (0.05s would become 0.067s, 0.08s would become 0.1s). To keep the average rate right, the time by
// which a countdown overshoots zero is credited to the next one: hitCDTick lets it go negative for the
// tick it crosses zero, and hitCDNext starts the next interval from that credit.
func hitCDTick(cd, dt float64) float64 {
	if cd > 0 {
		return cd - dt
	}
	return 0 // no cooldown running: any credit is spent
}

// hitCDNext is the cooldown after a hit made with cd on the clock. It cannot be shorter than 0, so an
// interval below one tick still means at most one hit per tick.
func hitCDNext(cd, interval float64) float64 { return math.Max(cd+interval, 0) }

// pushedAway is where a point at (x, y) ends up pushed d units away from (sx, sy), inside the court.
func (g *Game) pushedAway(x, y, sx, sy, d, fx, fy float64) (float64, float64) {
	dx, dy := x-sx, y-sy
	n := math.Hypot(dx, dy)
	if n < 1e-9 {
		dx, dy, n = fx, fy, math.Hypot(fx, fy)
	}
	return math.Min(math.Max(x+dx/n*d, 0), g.court.Length), math.Min(math.Max(y+dy/n*d, 0), g.court.Width)
}

func dist(a, b *Player) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// easedDamage cuts a hit on victim by its attacker's handicap. Only a duel has handicaps, so the attacker is the
// other slot. A hit that hurts still takes at least 1.
func (g *Game) easedDamage(victim *Player, dmg int) int {
	j := g.slotOf(victim)
	if dmg <= 0 || len(g.P) != 2 || j < 0 || g.Ease[1-j] == 0 {
		return dmg
	}
	return max(1, int(math.Round(float64(dmg)*float64(100-g.Ease[1-j])/100)))
}

// sweepHits reports whether a beam fired from src toward the facing (fx, fy)
// touched the target while it rotated from angle a0 down to a1 (degrees from
// the facing; counter-clockwise on screen is positive, so a0 >= a1).
//
// It tests the whole angular interval of the tick instead of the beam's final
// position, so a fast sweep cannot jump over a target between two ticks. The
// beam has width, so it reaches half-width/r degrees past its centre line.
func sweepHits(src, target *Player, fx, fy, a0, a1, length, width float64) bool {
	dx, dy := target.X-src.X, target.Y-src.Y
	r := math.Hypot(dx, dy)
	if r <= width/2 {
		return true // standing on the muzzle
	}
	if r > length {
		return false
	}
	// Screen y points down, so negate it to get counter-clockwise angles.
	bearing := math.Remainder(math.Atan2(-dy, dx)-math.Atan2(-fy, fx), 2*math.Pi) * 180 / math.Pi
	half := math.Asin(math.Min(1, width/2/r)) * 180 / math.Pi
	return bearing >= a1-half && bearing <= a0+half
}

func (g *Game) hit(victim *Player, dmg int) {
	dmg = g.easedDamage(victim, dmg)
	before := victim.HP
	victim.HP -= dmg
	if victim.HP < 0 {
		victim.HP = 0
	}
	if g.ultNow { // the damage of an ultimate is counted apart, for the charge it gives (gainCharge)
		if j := g.slotOf(victim); j >= 0 {
			g.ultLost[j] += before - victim.HP
		}
	}
}

// ultimateDamage says that the damage dealt from now until the returned function is called is an ultimate's: `defer g.ultimateDamage()()`.
func (g *Game) ultimateDamage() func() {
	g.ultNow = true
	return func() { g.ultNow = false }
}

// groundReach is the default band of a ground-level skill (0 up to groundZ); anyHeight is for skills that
// come from the sky or have no height limit.
var (
	groundReach = Reach{MinHeight: 0, MaxHeight: groundZ}
	anyHeight   = Reach{MinHeight: 0, MaxHeight: 1e6}
)

// Step advances the simulation by dt seconds and returns the effects to show.
func (g *Game) Step(dt float64) []Event {
	defer g.hideInGrass() // after everything has moved
	var events []Event
	var hp0 [maxSlots]int     // everyone's HP as the tick begins, for the ultimate's charge
	var ch0 [maxSlots]float64 // everyone's charge as the tick begins: an ultimate that starts empties it, which is how its first use is noticed
	for i := range g.P {
		hp0[i], ch0[i] = g.P[i].HP, g.P[i].Charge
	}
	for i := range g.P {
		p := &g.P[i]
		if len(g.P) > 2 && p.HP <= 0 {
			continue // a fallen character of a 2v2 stays out of the fight
		}

		// A frozen or held player is deaf to its keys until it thaws or lands: the held keys take effect
		// again afterwards.
		in := p.In
		if g.cfg.NoUltimate { // the Z keys are dead, whatever sends them
			in.Ult, in.Mega = false, false
		}
		if p.FrozenT > 0 || p.Held || p.StunT > 0 {
			if p.FrozenT > 0 {
				if p.FrozenT -= dt; p.FrozenT < 1e-9 {
					p.FrozenT = 0
				}
			}
			if p.StunT > 0 {
				if p.StunT -= dt; p.StunT < 1e-9 {
					p.StunT = 0
				}
			}
			in = Input{}
			carried := g.carried(i)
			keep := carried && g.gatheringBall(p) // a wave or a toss does not break an ultimate that is past its ring: it goes on from where the body is held
			if !keep {
				g.refundRing(i)
				if p.VoltTailT > 0 {
					p.Z = 0 // the Iron Tail hop is cut short: it drops back to the ground
				}
				p.DashT, p.VoltTailT, p.BallT, p.BreathT, p.UltT, p.BirdDive = 0, 0, 0, 0, 0, false // a dash, a charge, a breath or a gathering ultimate in progress is cut short
				g.dropToss(i)                                                                       // a Charizard caught mid-toss lets go
				g.dropInferno(i)                                                                    // and a bird it was still calling is gone
				g.dropLeaf(i)                                                                       // a Chikorita mid-hop or mid-slash is stopped
				g.dropMachamp(i)                                                                    // so is a Machamp mid-jump, mid-smash or mid-flurry
				g.dropGengar(i)                                                                     // and a Gengar comes up out of the ground
				g.dropGolem(i)                                                                      // a Golem stops rolling and a Rock Tomb jump is cut short
				p.VineChargeT, p.VineT, p.VineRecT = 0, 0, 0
				p.FrostT, p.FBeamT = 0, 0                              // Vulpix's spray and beam stop (a storm already running goes on, like Thunder)
				p.DriftT, p.TwistT, p.TwistRecT, p.ArrowT = 0, 0, 0, 0 // Rowlet's drift and the tornado's charge stop (a tornado already let go goes on)
				p.TailT, p.BubbleT = 0, 0                              // Gyarados's wind-up stops, and so does a Magikarp's beam of bubbles
				g.dropSurf(i)                                          // and it falls off its wave, which lets go of what it swept up
				g.dropJigglypuff(i)                                    // Jigglypuff's swing or roll is cut short
				g.dropPikachu(i)                                       // and Pikachu's tail chain
				g.dropEevee(i)                                         // so are Eevee's leaps, its jump and its ram
				g.dropMew(i)                                           // and Mew's headbutt
				p.PsStormT = 0                                         // a catch takes its Psystrike ball; the orbs already out fly on
				p.GrDash = 0                                           // Greninja's X Slash run stops
			}
		}
		// Bound by a vine: no walking and no movement skill (the others still work). Paralysis only slows
		// walking (see paralyzeFactor); skills cast normally.
		if p.BoundT > 0 {
			in.DX, in.DY, in.Skill, in.Punch, in.Toss, in.Pounce, in.Ram, in.Headbutt = 0, 0, false, false, false, false, false, false
			in.SteerX, in.SteerY = 0, 0
		}
		if p.SilentT > 0 { // under a Gengar's shadow: it can walk, but no skill starts
			in = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY, CastX: in.CastX, CastY: in.CastY, SteerX: in.SteerX, SteerY: in.SteerY, Pad: in.Pad}
		}
		if p.SleepT > 0 { // asleep: no walking and no skill, whatever the keys say; the sleep itself goes on whatever is done to it (stepSleep)
			in = Input{}
		}
		if p.UltT > 0 || p.BirdDive || p.GlaRootT > 0 || p.FallN > 0 || p.PsStormT > 0 { // gathering the ultimate (or diving): no other skill starts
			in = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY, CastX: in.CastX, CastY: in.CastY, SteerX: in.SteerX, SteerY: in.SteerY, Pad: in.Pad}
		} else if p.Kind == pichu && g.voltRooted(i) {
			in.Skill = false // its bolts are out and it stays where it is: no Volt Tackle either
		} else if p.Kind == chikorita && (g.giantRooted(i) || (in.Ult && p.Charge >= g.cfg.Chikorita.Ultimate.Max)) { // Giant Vines is on, or starts now: nothing else does
			in = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY, CastX: in.CastX, CastY: in.CastY, SteerX: in.SteerX, SteerY: in.SteerY, Pad: in.Pad, Ult: in.Ult}
		}
		if usesSkill(in) { // after whatever takes the keys away: only a key that reaches the character counts
			p.RevealT = g.cfg.Terrain.Grass.RevealDuration
		}
		for _, t := range []*float64{&p.BoundT, &p.ParalyzeT, &p.SlowT, &p.SilentT, &p.FurT} {
			if *t > 0 {
				if *t -= dt; *t < 1e-9 {
					*t = 0
				}
			}
		}
		if p.BoundT == 0 {
			p.BoundWater = false
		}
		if p.SlowT == 0 {
			p.SlowK = 0
		}
		if in.DX != 0 || in.DY != 0 {
			p.FX, p.FY = in.DX, in.DY
		}
		// The aim keeps its last value when nothing is held, like the facing.
		if n := math.Hypot(in.AimX, in.AimY); n > 1e-9 && !math.IsInf(n, 0) {
			p.AimX, p.AimY = in.AimX/n, in.AimY/n
		} else if in.DX != 0 || in.DY != 0 {
			n := math.Hypot(float64(in.DX), float64(in.DY))
			p.AimX, p.AimY = float64(in.DX)/n, float64(in.DY)/n
		}
		if p.DashCD > 0 {
			p.DashCD = math.Max(0, p.DashCD-dt)
		}

		// Pichu's skill, Volt Tackle: a plain press, like Pikachu's Iron Tail. Dragging the button (the right
		// stick, CastX/CastY) never aims it. The walking (left) stick pushed is the dash direction (so it can
		// still dash sideways out of a threat); with that stick let go it locks onto the nearest foe in sight,
		// and with no foe in sight (hidden in grass) it goes the way the left stick last pointed. A chain of
		// max_uses starts with the first press; the cooldown starts when the last one is spent or use_window
		// runs out.
		vt := g.cfg.Pichu.VoltTackle
		if p.VoltLeft > 0 {
			if p.VoltT -= dt; p.VoltT < 1e-9 {
				p.VoltLeft, p.VoltT, p.DashCD = 0, 0, vt.Cooldown
			}
		}
		if p.Kind == pichu && in.Skill && p.DashT == 0 && p.VoltTailT == 0 && (p.VoltLeft > 0 || p.DashCD == 0) && p.ThunderLeft == 0 && p.BallT == 0 {
			if in.AimX != 0 || in.AimY != 0 || in.DX != 0 || in.DY != 0 {
				p.DashX, p.DashY = p.AimX, p.AimY // the left stick's exact direction, put there above (the 8-way keys if there is no joystick)
			} else {
				p.DashX, p.DashY = g.seenOrStick(i, Input{}) // no stick: the nearest foe in sight, else the last stick direction
			}
			p.DashT, p.VoltHit, p.AtkID = vt.Duration, false, g.newAttack()
			if p.VoltLeft == 0 {
				p.VoltLeft, p.VoltT = vt.MaxUses, vt.UseWindow
			}
			if p.VoltLeft--; p.VoltLeft == 0 {
				p.VoltT, p.DashCD = 0, vt.Cooldown
			}
		}

		// Snorlax's Hyper Beam: charge -> sweep -> recharge. It is rooted through all
		// three. The aim is locked on the opponent's position when the beam is used.
		busy := false
		casting := false                             // Pichu is rooted while Thunder runs
		if p.Kind == snorlax || p.Kind == gyarados { // Gyarados has Snorlax's Hyper Beam, and none of its other skills
			hb := g.cfg.beamOf(p.Kind)
			if p.Kind == snorlax && p.JumpCD > 0 {
				if p.JumpCD -= dt; p.JumpCD < 1e-9 {
					p.JumpCD = 0
				}
			}
			if p.RechargeT > 0 {
				if p.RechargeT -= dt; p.RechargeT < 1e-9 {
					p.RechargeT = 0
				}
			}
			if p.BeamCD > 0 {
				if p.BeamCD -= dt; p.BeamCD < 1e-9 {
					p.BeamCD = 0
				}
			}
			punchBusy := p.PunchT > 0 || p.PunchLeft > 0 || p.PunchRecover > 0
			if p.BeamT == 0 && p.SweepT == 0 && p.RechargeT == 0 && p.BeamCD == 0 && in.Beam && p.Z == 0 && !punchBusy && p.TailT == 0 && !p.surfing() {
				// the way dragged out, else at the foe in sight; a tap with none in sight does nothing
				if dx, dy, ok := g.handAim(i, in); ok {
					p.BeamX, p.BeamY = dx, dy
					p.BeamT = hb.ChargeDuration
					p.BeamCD = hb.Cooldown
				}
			}
			if p.BeamT > 0 {
				if p.BeamT -= dt; p.BeamT < 1e-9 { // charged: the beam starts at +angle
					p.BeamT = 0
					p.SweepT = hb.SweepDuration
					p.BeamA = hb.SweepAngle
					p.SweptHit, p.BeamHitCD = false, 0
					p.SweepID++
					for j := range g.Balls {
						g.Balls[j].HitCD = 0 // a new sweep hits at once
					}
				}
			} else if p.SweepT > 0 {
				prev := p.BeamA
				if p.SweepT -= dt; p.SweepT < 1e-9 {
					p.SweepT = 0
				}
				p.BeamA = hb.SweepAngle * (2*p.SweepT/hb.SweepDuration - 1) // +angle -> -angle
				p.BeamHitCD = hitCDTick(p.BeamHitCD, dt)
				// Like the landing shock, the beam travels along the ground and misses airborne targets.
				// It hits again every hit_interval for as long as the target stays in the beam (0 = once per sweep).
				ready := p.BeamHitCD <= 1e-9 && (hb.HitInterval > 0 || !p.SweptHit)
				if ready {
					landed := false
					for _, j := range g.foes(i) {
						if foe := &g.P[j]; hb.Reach.hits(foe) && sweepHits(p, foe, p.BeamX, p.BeamY, prev, p.BeamA, hb.Length+g.radius(j), hb.Width+2*g.radius(j)) {
							g.hit(foe, hb.Damage)
							g.knockBack(p.X, p.Y, foe, hb.Knockback, p.BeamX, p.BeamY)
							landed = true
						}
					}
					if landed {
						p.SweptHit, p.BeamHitCD = true, hitCDNext(p.BeamHitCD, hb.HitInterval)
					}
				}
				// A ball is hit like a player: at once, then every hit_interval while it stays in the beam
				// (0 = once per sweep). Each hit also pushes it away from Snorlax by the beam's mass minus
				// the ball's, so a heavy beam can hold a light ball back while the ball keeps flying forward.
				for j := range g.Balls {
					b := &g.Balls[j]
					br, push := g.ballRadius(b), math.Max(0, hb.Mass-g.ballMass(b))
					b.HitCD = hitCDTick(b.HitCD, dt)
					ready := b.HitCD <= 1e-9 && (hb.HitInterval > 0 || b.LastSweep != p.SweepID)
					if ready && sweepHits(p, &Player{X: b.X, Y: b.Y}, p.BeamX, p.BeamY, prev, p.BeamA, hb.Length+br, hb.Width+2*br) {
						b.HP -= hb.Damage
						b.LastSweep, b.HitCD = p.SweepID, hitCDNext(b.HitCD, hb.HitInterval)
						b.X, b.Y = g.pushedAway(b.X, b.Y, p.X, p.Y, push, p.BeamX, p.BeamY)
					}
				}
				if p.SweepT == 0 {
					p.RechargeT = hb.RechargeDuration
				}
			}
			if p.Kind == snorlax {
				events = append(events, g.stepIcePunch(i, in, dt)...)
			}
			busy = p.BeamT > 0 || p.SweepT > 0 || p.RechargeT > 0 || p.PunchT > 0 || p.PunchLeft > 0 || p.PunchRecover > 0
		}

		if p.Kind == charizard {
			events = append(events, g.stepCharizard(i, in, dt)...)
			casting = p.TossPhase != tossNone || p.InfT > 0 || p.MetT > 0 // rooted but for the dash itself, which moves it; and rooted while it calls its bird
		}

		if p.Kind == chikorita {
			events = append(events, g.stepChikorita(i, in, dt)...)
			casting = p.LeafPhase != leafNone || p.vineBusy() // the hop and the advance move it themselves; the vines root it
		}

		if p.Kind == vulpix {
			events = append(events, g.stepVulpix(i, in, dt)...)
			casting = p.FBeamT > 0 || p.Rode // the stick steers the beam, not the body; and the ride moves Vulpix itself
		}

		if p.Kind == magikarp {
			events = append(events, g.stepMagikarp(i, in, dt)...)
		}

		if p.Kind == gyarados {
			var ev []Event
			ev, casting = g.stepGyarados(i, in, dt) // the hop roots it; the beam roots it through `busy`
			events = append(events, ev...)
		}

		if isBrawler(p.Kind) {
			var ev []Event
			ev, casting = g.stepMachamp(i, in, dt) // the tree jump and the flurry move it themselves; the smash roots it
			events = append(events, ev...)
		}

		if p.Kind == greninja {
			var ev []Event
			ev, casting = g.stepGreninja(i, in, dt) // the X Slash run moves it itself
			events = append(events, ev...)
		}
		if p.Kind == eevee {
			var ev []Event
			ev, casting = g.stepEevee(i, in, dt) // the leaps and the jump move it itself; the wave and its summoning root it
			events = append(events, ev...)
		}
		if p.Kind == mew {
			var ev []Event
			ev, casting = g.stepMew(i, in, dt) // Zen Headbutt moves it itself
			events = append(events, ev...)
		}
		if p.Kind == pikachu {
			var ev []Event
			ev, casting = g.stepPikachu(i, in, dt) // a cut carries it forward itself
			events = append(events, ev...)
		}
		if p.Kind == jigglypuff {
			var ev []Event
			ev, casting = g.stepJigglypuff(i, in, dt) // the wind-up and the follow-through root it
			events = append(events, ev...)
		}

		if p.Kind == gengar {
			var ev []Event
			ev, casting = g.stepGengar(i, in, dt) // the charge of a Shadow Ball roots it
			events = append(events, ev...)
		}

		if p.Kind == golem {
			var ev []Event
			ev, casting = g.stepGolem(i, in, dt) // the roll moves it itself
			events = append(events, ev...)
		}

		if p.Kind == rowlet {
			var ev []Event
			ev, casting = g.stepRowlet(i, in, dt) // the drift moves it itself; the tornado's charge and recovery root it
			events = append(events, ev...)
		}

		// Pichu's Thunder. Pichu cannot move until the last bolt has struck, and a
		// new cast waits for the current one to finish. Bolts come from the sky, so
		// height gives no cover. Each strike is also fired up into the sky from Pichu.
		if p.Kind == pichu {
			th := g.cfg.Pichu.Thunder
			if p.ThunderCD > 0 {
				if p.ThunderCD -= dt; p.ThunderCD < 1e-9 {
					p.ThunderCD = 0
				}
			}
			if x, y, fixed, ok := g.thunderAim(i, in); in.Thunder && ok && p.ThunderLeft == 0 && p.ThunderCD == 0 && p.BallT == 0 {
				p.ThunderLeft, p.ThunderIn = th.Strikes, th.Delay
				p.ThunderCD = th.Cooldown
				if p.VoltTailT > 0 {
					p.Z = 0 // the Iron Tail hop stops: it drops back to the ground
				}
				p.DashT, p.VoltTailT = 0, 0 // a dash in progress (or begun this tick) stops: casting roots Pichu at once
				p.ShadowX, p.ShadowY, p.ThunderFixed = x, y, fixed
			}
			casting = p.ThunderLeft > 0 // rooted through the tick of the last bolt, free from the next
			if p.ThunderLeft > 0 {
				if foe := g.nearestSeenFoe(i); foe != nil && !p.ThunderFixed { // chase, without overshooting; a foe lost in the grass is not chased
					dx, dy := foe.X-p.ShadowX, foe.Y-p.ShadowY
					if d := math.Hypot(dx, dy); d > 0 {
						step := math.Min(d, th.FollowSpeed*dt)
						p.ShadowX += dx / d * step
						p.ShadowY += dy / d * step
					}
				}
				p.ThunderIn -= dt
				for p.ThunderLeft > 0 && p.ThunderIn < 1e-9 { // a loop so a tiny interval cannot lose bolts
					events = append(events, Event{T: "skybolt", X: p.X, Y: p.Y}, Event{T: "thunder", X: p.ShadowX, Y: p.ShadowY})
					for j := range g.Balls { // the bolt wears down the other player's projectiles, pillars and stones caught in it, whether or not it hits a body
						if b := &g.Balls[j]; g.side(b.Owner) != g.side(i) && math.Hypot(b.X-p.ShadowX, b.Y-p.ShadowY) <= th.Radius+g.ballRadius(b) {
							b.HP -= th.Damage
						}
					}
					for _, j := range g.foes(i) {
						if foe := &g.P[j]; th.Reach.hits(foe) && math.Hypot(foe.X-p.ShadowX, foe.Y-p.ShadowY) <= th.Radius+g.radius(j) {
							g.hit(foe, th.Damage)
						}
					}
					p.ThunderLeft--
					p.ThunderIn += th.Interval
				}
			}
		}

		// Pichu's Electro Ball: charge rooted, then throw it. Cast with a direction the player chose (see Input.CastX)
		// the ball goes that way; cast without, the aim follows the opponent while charging, so the ball goes where it
		// stands when the charge ends. Only one charge or Thunder cast at a time.
		if p.Kind == pichu {
			bc := g.cfg.Pichu.ElectroBall
			if p.BallCD > 0 {
				if p.BallCD -= dt; p.BallCD < 1e-9 {
					p.BallCD = 0
				}
			}
			if in.Ball && p.BallT == 0 && p.ThunderLeft == 0 && p.BallCD == 0 && (dragged(in) || (!g.manualAim(i) && g.nearestSeenFoe(i) != nil)) {
				p.BallT, p.BallCD = bc.ChargeTime, bc.Cooldown
				if p.VoltTailT > 0 {
					p.Z = 0 // the Iron Tail hop stops: it drops back to the ground
				}
				p.DashT, p.VoltTailT = 0, 0 // charging roots Pichu at once
				p.BallLock = false
				if n := math.Hypot(in.CastX, in.CastY); n > 1e-9 && !math.IsInf(n, 0) {
					p.BallDX, p.BallDY, p.BallLock = in.CastX/n, in.CastY/n, true
				}
			}
			if p.BallT > 0 {
				casting = true  // rooted through the tick of the throw, free from the next
				if p.BallLock { // the aim chosen at the cast, whatever the stick says meanwhile
					p.AimX, p.AimY = p.BallDX, p.BallDY
				} else if f := g.nearestSeenFoe(i); f != nil { // it turns after a foe in sight; one that hid leaves the aim where it was
					if dx, dy := unit(f.X-p.X, f.Y-p.Y); dx != 0 || dy != 0 {
						p.AimX, p.AimY = dx, dy
					}
				}
				if p.BallT -= dt; p.BallT < 1e-9 {
					p.BallT = 0
					off := g.radius(i) + bc.Radius + 1 // start just clear of Pichu's body
					g.Balls = append(g.Balls, Ball{Owner: i, X: p.X + p.AimX*off, Y: p.Y + p.AimY*off, DX: p.AimX, DY: p.AimY, HP: bc.HP})
				}
			}
		}

		ev, rooted := g.stepUltimate(i, in, dt)
		events = append(events, ev...)
		casting = casting || rooted
		g.liftUltimate(i, dt)

		if p.DashT > 0 {
			// Steering is locked while dashing. The last step is clipped so the
			// total distance is exact whatever the tick length.
			step := math.Min(dt, p.DashT)
			v := vt.Distance / vt.Duration
			x0, y0 := p.X, p.Y
			p.X = math.Min(math.Max(p.X+p.DashX*v*step, 0), g.court.Length)
			p.Y = math.Min(math.Max(p.Y+p.DashY*v*step, 0), g.court.Width)
			if p.DashT -= step; p.DashT < 1e-9 {
				p.DashT = 0
				if vt.TailDuration > 0 { // the dash is over: step and slap with the tail (Iron Tail)
					p.VoltTailT, p.VoltTailHits = vt.TailDuration, map[int]bool{} // same AtkID: a solid is worn down once per whole attack
					p.VoltTailX, p.VoltTailY = p.DashX, p.DashY
				}
			}
			g.hurtSolidsOnce(i, p.AtkID, vt.Reach, vt.Damage, func(x, y, r float64) bool { return segDist(x, y, x0, y0, p.X, p.Y) <= vt.Radius+r }) // the body wears down what it runs into
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; !p.VoltHit && vt.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= vt.Radius+g.radius(j) {
					events = append(events, g.contact(i, j, vt.Mass)...)
				}
			}
		} else if p.VoltTailT > 0 {
			// The tail slap after a Volt Tackle dash: Pichu hops tail_step_distance along the dash over
			// tail_duration (steering locked, like the dash), turning as it goes so the tail swings round;
			// its height is a parabola peaking at tail_jump_height, landing as the tail comes down.
			// A foe within radius + its body along the step takes tail_damage once.
			step := math.Min(dt, p.VoltTailT)
			x0, y0 := p.X, p.Y
			if vt.TailDuration > 0 {
				v := vt.TailStepDistance / vt.TailDuration
				p.X = math.Min(math.Max(p.X+p.VoltTailX*v*step, 0), g.court.Length)
				p.Y = math.Min(math.Max(p.Y+p.VoltTailY*v*step, 0), g.court.Width)
			}
			landed := false
			if p.VoltTailT -= step; p.VoltTailT < 1e-9 {
				p.VoltTailT, landed = 0, true // the tail comes down on the ground at the end of the slap
			}
			if landed {
				p.Z = 0
			} else if vt.TailDuration > 0 {
				u := 1 - p.VoltTailT/vt.TailDuration
				p.Z = 4 * vt.TailJumpHeight * u * (1 - u) // a parabola peaking at tail_jump_height halfway
			}
			g.hurtSolidsOnce(i, p.AtkID, vt.Reach, vt.TailDamage, func(x, y, r float64) bool { return segDist(x, y, x0, y0, p.X, p.Y) <= vt.Radius+r })
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; !p.VoltTailHits[j] && vt.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= vt.Radius+g.radius(j) {
					p.VoltTailHits[j] = true
					g.hit(foe, vt.TailDamage)
					g.knockBack(foe.X, foe.Y, foe, vt.TailKnockback, p.VoltTailX, p.VoltTailY) // shoved the way the attack goes
				}
			}
			if landed {
				// The tail slams the ground and swings out a silver crescent slash along the step
				// direction: it bursts the ground open at the strike point (a tail's reach ahead of
				// Pichu) and every foe the slash reaches takes the same tail_damage and knockback
				// as the tail itself — but a foe the tail already struck is not struck twice.
				reach := vt.Radius + g.radius(i)
				sx, sy := p.X+p.VoltTailX*reach, p.Y+p.VoltTailY*reach
				slashR := vt.TailSlashRange
				for _, j := range g.foes(i) {
					foe := &g.P[j]
					if p.VoltTailHits[j] || !vt.Reach.hits(foe) {
						continue
					}
					// In the slash's sweep: within slashR of the strike point and not behind Pichu.
					if math.Hypot(foe.X-sx, foe.Y-sy) <= slashR+g.radius(j) && (foe.X-p.X)*p.VoltTailX+(foe.Y-p.Y)*p.VoltTailY >= 0 {
						p.VoltTailHits[j] = true
						g.hit(foe, vt.TailDamage)
						g.knockBack(foe.X, foe.Y, foe, vt.TailKnockback, p.VoltTailX, p.VoltTailY)
					}
				}
				events = append(events, Event{T: "volttail", X: sx, Y: sy, R: slashR, DX: p.VoltTailX, DY: p.VoltTailY})
			}
		} else if n := math.Hypot(float64(in.DX), float64(in.DY)); !busy && !casting && n > 0 {
			// Normalise diagonals so they are not faster. Snorlax steers at its own speeds in
			// the air: rising is the first half of the jump, falling the second.
			v := g.walkSpeedOf(p)
			if p.Kind == charizard && p.FlyT > 0 {
				v = g.charizardP(p).Fly.Speed
			}
			if p.Kind == magikarp && p.HopLeft > 0 {
				v = g.magikarpAirSpeed(p)
			}
			if p.Kind == gengar && p.SneakT > 0 {
				v = g.sneakSpeed(p)
			}
			if p.Kind == pikachu && p.Z > 0 {
				v = g.cfg.Pikachu.Jump.AirSpeedSecondHalf
				if p.VZ > 0 {
					v = g.cfg.Pikachu.Jump.AirSpeedFirstHalf
				}
			}
			if p.Kind == pikachu && p.SpinT > 0 {
				sg := g.pikaSpinGround(p) // the top picks up speed as it goes
				v = sg.Speed + (sg.EndSpeed-sg.Speed)*math.Max(0, math.Min(1, 1-p.SpinT/sg.Duration))
				if p.SpinAir {
					v = g.cfg.Pikachu.Spin.Air.Speed
				}
			}
			if p.Kind == jigglypuff && p.JpJump {
				v = g.cfg.Jigglypuff.Jump.AirSpeedSecondHalf
				if p.VZ > 0 {
					v = g.cfg.Jigglypuff.Jump.AirSpeedFirstHalf
				}
			}
			if p.Kind == snorlax && p.Z > 0 {
				v = g.cfg.Snorlax.Jump.AirSpeedSecondHalf
				if p.VZ > 0 {
					v = g.cfg.Snorlax.Jump.AirSpeedFirstHalf
				}
			}
			v *= float64(100-g.ease(i)) / 100 // the handicap slows every way of walking, flying and steering in the air
			v *= g.frostFactor(i)             // so does Vulpix's frost, or speeds it up
			v *= g.waterFactor(i)             // and wading through a pool
			if p.SlowT > 0 {
				v *= 1 - p.SlowK // and a slow: an arrow's, or a giant vine's
			}
			v *= g.paralyzeFactor(p) // paralysis: 100% slow at first, recovering linearly to full speed
			p.X += float64(in.DX) / n * v * dt
			p.Y += float64(in.DY) / n * v * dt
		}
		p.X = math.Min(math.Max(p.X, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y, 0), g.court.Width)
		g.blockByPillars(i)

		// Snorlax's skill: jump. Exact parabola so height and air time match the config.
		if p.Kind == snorlax && in.Skill && p.Z == 0 && !busy && p.JumpCD == 0 {
			p.VZ = g.cfg.jumpV()
			p.JumpCD = g.cfg.Snorlax.Jump.Cooldown // counted from the moment of take-off
		}
		landed := false
		if p.Kind == snorlax && !p.Held && !p.airborne() && (p.Z > 0 || p.VZ > 0) { // a body in a throw has its height from the throw
			gr := g.cfg.gravity()
			p.Z += p.VZ*dt - 0.5*gr*dt*dt
			p.VZ -= gr * dt
			if p.Z <= 1e-9 { // not 0: the parabola ends at 0 on the tick, but rounding can leave +3e-15
				p.Z, p.VZ, landed = 0, 0, true
			}
		}

		// The slam resolves on the landing frame, not while falling.
		if landed {
			events = append(events, Event{T: "slam", X: p.X, Y: p.Y, R: g.cfg.Snorlax.Jump.SlamRadius}) // the client draws the real reach
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; dist(p, foe) < g.cfg.Snorlax.Jump.SlamRadius+g.radius(j) && g.cfg.Snorlax.Jump.Reach.hits(foe) {
					g.hit(foe, g.cfg.Snorlax.Jump.Damage)
				}
			}
			for j := range g.Balls { // the shock wave is a ground attack: it hits balls too
				b := &g.Balls[j]
				if math.Hypot(b.X-p.X, b.Y-p.Y) < g.cfg.Snorlax.Jump.SlamRadius+g.ballRadius(b) {
					b.HP -= g.cfg.Snorlax.Jump.Damage
				}
			}
			if jp := g.cfg.Snorlax.Jump; jp.EarthquakeRadius > 0 { // and the ground goes on shaking round the spot
				if len(g.Quakes) >= maxQuakes {
					g.Quakes = g.Quakes[1:]
				}
				g.Quakes = append(g.Quakes, quake{Owner: i, X: p.X, Y: p.Y, Left: jp.EarthquakeDuration, Next: jp.EarthquakeInterval})
				events = append(events, Event{T: "quake", S: i, X: p.X, Y: p.Y, R: jp.EarthquakeRadius, L: jp.EarthquakeDuration, I: jp.EarthquakeInterval})
			}
		}
	}
	g.tickFrost(dt)
	g.tickFires(dt)
	g.stepTerrain(dt)
	g.tickQuakes(dt)
	events = append(events, g.tickWhirls(dt)...)
	g.stepShards(dt)
	events = append(events, g.stepRockBalls(dt)...)
	g.stepWells(dt)
	events = append(events, g.stepGlaciates(dt)...)
	events = append(events, g.stepStars(dt)...)
	events = append(events, g.stepSands(dt)...)
	g.stepSurf(dt)
	events = append(events, g.stepShowers(dt)...)
	events = append(events, g.stepBalls(dt)...)
	events = append(events, g.stepTwirl(dt)...)
	events = append(events, g.stepBursts(dt)...)
	events = append(events, g.stepJuggle(dt)...)
	g.stepMarks(dt)
	events = append(events, g.stepArcs(dt)...)
	g.stepSlides(dt)
	for i := range g.P {
		if g.P[i].Charge < ch0[i] { // the ultimate started this tick: this character has had its one
			g.UltUsed[i] = true
		}
	}
	g.showTheHit(hp0) // before gainCharge, which clears hpAdj
	g.gainCharge(hp0, dt)
	g.stepBars()
	return events
}

// stepIcePunch runs Snorlax's Ice Punch: charge -> dash -> recharge, rooted through all three. The aim is
// the direction held when the charge ends. The fist hits whatever it touches along the dash, once.
func (g *Game) stepIcePunch(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	ip := g.cfg.Snorlax.IcePunch
	if p.PunchCD > 0 {
		if p.PunchCD -= dt; p.PunchCD < 1e-9 {
			p.PunchCD = 0
		}
	}
	idle := p.PunchT == 0 && p.PunchLeft == 0 && p.PunchRecover == 0
	if in.Punch && idle && p.BeamT == 0 && p.SweepT == 0 && p.RechargeT == 0 && p.Z == 0 && p.PunchCD == 0 {
		p.PunchT, p.PunchCD = ip.ChargeDuration, ip.Cooldown
	}
	switch {
	case p.PunchT > 0:
		if p.PunchT -= dt; p.PunchT < 1e-9 { // charged: go
			p.PunchT = 0
			p.PunchDX, p.PunchDY = p.AimX, p.AimY
			p.PunchLeft, p.PunchHit = ip.Distance, false
			p.PunchID++
		}
	case p.PunchLeft > 0:
		step := math.Min(ip.Speed*dt, p.PunchLeft)
		x0, y0 := p.X, p.Y
		p.X = math.Min(math.Max(p.X+p.PunchDX*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.PunchDY*step, 0), g.court.Width)
		if p.PunchLeft -= step; p.PunchLeft < 1e-9 {
			p.PunchLeft, p.PunchRecover = 0, ip.RechargeDuration
		}
		// Like the other ground attacks it misses an airborne opponent. Tested along the whole step so a
		// fast fist cannot jump over a body between two ticks.
		for _, j := range g.foes(i) {
			if foe := &g.P[j]; !p.PunchHit && ip.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= ip.Radius+g.radius(j) {
				events = append(events, g.contact(i, j, ip.Mass)...)
			}
		}
		for j := range g.Balls {
			b := &g.Balls[j]
			if b.LastPunch != p.PunchID && segDist(b.X, b.Y, x0, y0, p.X, p.Y) <= ip.Radius+g.ballRadius(b) {
				b.LastPunch = p.PunchID
				b.HP -= ip.Damage
				// carried along the dash by the mass the punch has over the ball
				push := math.Max(0, ip.Mass-g.ballMass(b))
				b.X, b.Y = g.pushedAway(b.X, b.Y, b.X-p.PunchDX, b.Y-p.PunchDY, push, p.PunchDX, p.PunchDY)
			}
		}
	case p.PunchRecover > 0:
		if p.PunchRecover -= dt; p.PunchRecover < 1e-9 {
			p.PunchRecover = 0
		}
	}
	return events
}

// stepBalls flies the projectiles. An Electro Ball blows up when it touches the opponent, reaches a wall or
// runs out of HP, and the blast also burns the fire balls and leaves caught in it. A Razor Leaf hangs where it was
// scattered until its delay is up, then shoots at the opponent and is spent when it touches it, reaches a wall or runs out of HP. A fire ball is spent when it touches the
// opponent (hurting it), reaches a wall, runs out of range or runs out of HP.
func (g *Game) stepBalls(dt float64) []Event {
	var events []Event
	bc, rl := g.cfg.Pichu.ElectroBall, g.cfg.Chikorita.RazorLeaf
	ar, tn := g.cfg.Rowlet.Arrows, g.cfg.Rowlet.Tornado
	type blast struct{ x, y float64 }
	var blasts []blast
	kept := g.Balls[:0]
	var born []Ball // what the balls of this tick give birth to: they are put in after the loop, not in the array it is going through
	for _, b := range g.Balls {
		b.X0, b.Y0 = b.X, b.Y
		if solid(b.K) {
			if b.HP > 0 {
				b.GrindCD = math.Max(0, b.GrindCD-dt)
				b.SolidCD = math.Max(0, b.SolidCD-dt)
				if !b.Carried && b.Z > 0 { // let go: it comes back down
					b.Z = math.Max(0, b.Z-g.cfg.Rowlet.Tornado.LiftHeight/g.cfg.fallTime()*dt)
				}
				if b.Life -= dt; b.Life > 1e-9 {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballFist {
			if b.HP > 0 {
				cp := g.brawler(b.Owner).CometPunch
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return cp.Reach.hits(f) && math.Hypot(f.X-b.X, f.Y-b.Y) <= cp.Radius+rad
				}); ok {
					g.ultNow = g.P[b.Owner].gigantamax() // a Gigantamax Machamp's fists are its ultimate's
					g.hit(foe, cp.Damage)
					g.ultNow = false
					if !foe.Held { // a body pinned by a tornado stays where it is held
						g.knockBack(b.X, b.Y, foe, cp.Knockback, b.DX, b.DY)
					}
					events = append(events, Event{T: "leaf", X: foe.X, Y: foe.Y})
					continue
				}
				if b.Life -= dt; b.Life > 1e-9 {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballClone {
			if xs := g.cfg.Greninja.XSlash; b.Left > 0 && b.HP > 0 { // a clone running its X Slash: it goes through the foes it meets and stops when its run is over
				step := math.Min(xs.Speed*dt, b.Left)
				x0, y0 := b.X, b.Y
				b.X, b.Y = math.Min(math.Max(b.X+b.DX*step, 0), g.court.Length), math.Min(math.Max(b.Y+b.DY*step, 0), g.court.Width)
				b.Left -= step
				for _, j := range g.foes(b.Owner) { // it passes through: each foe on the way is cut once
					if foe := &g.P[j]; b.Hits&(1<<j) == 0 && xs.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, b.X, b.Y) <= xs.Radius+g.radius(j) {
						b.Hits |= 1 << j
						g.hit(foe, xs.CloneDamage) // a clone's cut does not stun: only the body's does
						events = append(events, Event{T: "xslash", X: foe.X, Y: foe.Y, DX: b.DX, DY: b.DY, R: xs.Scale, K: 1})
					}
				}
				if b.X == x0 && b.Y == y0 {
					b.Left = 0
				}
			}
			if b.Life -= dt; b.HP > 0 && b.Life > 1e-9 {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballWater {
			if b.HP > 0 {
				sh := g.cfg.Greninja.Shuriken
				x0, y0 := b.X, b.Y
				b.X += b.DX * sh.Speed * dt
				b.Y += b.DY * sh.Speed * dt
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return sh.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= sh.Radius+rad
				}); ok {
					g.hit(foe, ballDamageOf(b.Clone, sh.Damage, sh.CloneDamage))
					events = append(events, Event{T: "waterhit", X: foe.X, Y: foe.Y})
					continue
				}
				if b.X > 0 && b.X < g.court.Length && b.Y > 0 && b.Y < g.court.Width {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballGiantStar {
			gs := g.cfg.Greninja.GiantShuriken
			boom := b.HP <= 0 // shot down where it is
			if !boom {
				x0, y0 := b.X, b.Y
				step := gs.Speed * dt
				if b.Aimed { // thrown at a spot: it goes that far and bursts
					step = math.Min(step, b.Left)
					b.Left -= step
					boom = b.Left <= 1e-9
				}
				b.X += b.DX * step
				b.Y += b.DY * step
				if b.X <= 0 || b.X >= g.court.Length || b.Y <= 0 || b.Y >= g.court.Width {
					b.X = math.Min(math.Max(b.X, 0), g.court.Length)
					b.Y = math.Min(math.Max(b.Y, 0), g.court.Width)
					boom = true
				}
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return gs.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= gs.Radius+rad
				}); ok {
					b.X, b.Y = closestOnSegment(foe.X, foe.Y, x0, y0, b.X, b.Y)
					boom = true
				}
			}
			if !boom {
				kept = append(kept, b)
				continue
			}
			events = append(events, g.giantBlast(&b)...)
			continue
		}
		if b.K == ballSlash {
			if b.HP > 0 {
				sl := g.cfg.Rowlet.Tailwind.Slash
				x0, y0 := b.X, b.Y
				b.X += b.DX * sl.Speed * dt
				b.Y += b.DY * sl.Speed * dt
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return sl.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= sl.Radius+rad
				}); ok {
					g.hit(foe, sl.Damage)
					events = append(events, Event{T: "airhit", X: foe.X, Y: foe.Y})
					continue
				}
				if b.X > 0 && b.X < g.court.Length && b.Y > 0 && b.Y < g.court.Width {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballArrow {
			if b.HP > 0 {
				x0, y0 := b.X, b.Y
				b.X += b.DX * ar.Speed * dt
				b.Y += b.DY * ar.Speed * dt
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return ar.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= ar.Radius+rad
				}); ok {
					g.hit(foe, ar.Damage)
					g.slow(foe, ar.SlowDuration, ar.Slow)
					events = append(events, Event{T: "leaf", X: foe.X, Y: foe.Y})
					continue
				}
				if b.X > 0 && b.X < g.court.Length && b.Y > 0 && b.Y < g.court.Width {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballTornado {
			if b.HP <= 0 {
				continue // blown away: whoever it held is let go by stepTwirl
			}
			if b.Caught { // it holds the opponent where it caught it, and Life is the spin time left
				if b.Life -= dt; b.Life > 1e-9 {
					kept = append(kept, b)
				}
				continue
			}
			sp := g.spinOf(&b)
			// It chases the nearest foe without overshooting, for `distance` of travel or `duration` seconds (a still one only waits).
			// With nobody in sight it runs on the way it was sent (or last went).
			if foe := g.seenFoeNearTo(b.Owner, b.X, b.Y); !b.Still && foe != nil {
				if d := math.Hypot(foe.X-b.X, foe.Y-b.Y); d > 1e-9 {
					b.DX, b.DY = (foe.X-b.X)/d, (foe.Y-b.Y)/d
					step := math.Min(math.Min(tn.Speed*dt, b.Left), d)
					b.X += b.DX * step
					b.Y += b.DY * step
					b.Left -= step
				}
			} else if !b.Still {
				step := math.Min(tn.Speed*dt, b.Left)
				b.X, b.Y = g.clampX(b.X+b.DX*step), g.clampY(b.Y+b.DY*step)
				b.Left -= step
			}
			b.Life -= dt
			if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
				return (!f.Held || (b.Still && f.Juggle && f.Z >= f.JuggleH-1e-6)) && f.Twirl == twirlNone && sp.Reach.hits(f) && math.Hypot(f.X-b.X, f.Y-b.Y) <= g.tornadoRadius(&b)+rad
			}); ok {
				b.Caught, b.Life, b.Prey = true, sp.SpinDuration, g.slotOf(foe)+1
				foe.Twirl, foe.Held, foe.VZ, foe.TwirlIn = twirlSpin, true, 0, sp.SpinInterval
				foe.Tw, foe.TwZ0, foe.Juggle, foe.JuggleFree, foe.TwUlt = sp, 0, false, false, b.Still // Brave Bird's tornado is part of its ultimate
				if b.Still {                                                                           // Brave Bird's tornado takes a body where it hangs, even high in the air, and lifts it from there
					foe.TwZ0 = foe.Z
				}
				events = append(events, Event{T: "leaf", X: foe.X, Y: foe.Y})
				kept = append(kept, b)
				continue
			}
			if (b.Left > 1e-9 || b.Still) && b.Life > 1e-9 {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballShadow {
			sb := g.cfg.Gengar.ShadowBall
			boom := b.HP <= 0 // shot down where it is
			if !boom {
				x0, y0 := b.X, b.Y
				b.X += b.DX * sb.Speed * dt
				b.Y += b.DY * sb.Speed * dt
				if b.X <= 0 || b.X >= g.court.Length || b.Y <= 0 || b.Y >= g.court.Width {
					b.X = math.Min(math.Max(b.X, 0), g.court.Length)
					b.Y = math.Min(math.Max(b.Y, 0), g.court.Width)
					boom = true
				}
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return sb.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= sb.Radius+rad
				}); ok {
					b.X, b.Y = closestOnSegment(foe.X, foe.Y, x0, y0, b.X, b.Y) // it bursts where it met the opponent
					boom = true
				}
			}
			if !boom {
				kept = append(kept, b)
				continue
			}
			events = append(events, g.shadowBlast(b.Owner, b.X, b.Y)...)
			continue
		}
		if b.K == ballGiantHead {
			alive, nb, ev := g.stepGiantHead(&b, dt)
			born = append(born, nb...)
			events = append(events, ev...)
			if alive {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballGiantVine {
			alive, ev := g.stepGiantVine(&b, dt)
			events = append(events, ev...)
			if alive {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballVolt {
			alive, ev := g.stepVoltBolt(&b, dt)
			events = append(events, ev...)
			if alive {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballNote {
			alive, ev := g.stepNote(&b, dt)
			events = append(events, ev...)
			if alive {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballGhost {
			if b.HP > 0 {
				gf, owner := g.ghostFireOf(b.Ult), &g.P[b.Owner]
				x0, y0 := b.X, b.Y
				if !b.Back {
					step := math.Min(gf.SpreadSpeed*dt, b.Left)
					b.X, b.Y, b.Left = b.X+b.DX*step, b.Y+b.DY*step, b.Left-step
					b.Back = b.Left <= 1e-9
				} else { // straight at where its owner is now
					dx, dy := owner.X-b.X, owner.Y-b.Y
					d := math.Hypot(dx, dy)
					if d <= g.radius(b.Owner)+gf.Radius+gf.ConvergenceSpeed*dt {
						continue // home
					}
					b.X, b.Y = b.X+dx/d*gf.ConvergenceSpeed*dt, b.Y+dy/d*gf.ConvergenceSpeed*dt
				}
				b.FoeCD = hitCDTick(b.FoeCD, dt)
				if b.FoeCD <= 1e-9 && (!b.Hit || gf.RehitInterval > 0) {
					if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
						return gf.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= gf.Radius+rad
					}); ok {
						b.Hit, b.FoeCD = true, hitCDNext(b.FoeCD, gf.RehitInterval)
						g.ultNow = b.Ult // a Gigantamax Gengar's flames are its ultimate's
						g.hit(foe, gf.Damage)
						g.ultNow = false
						if gf.BurstScale > 0 { // the burst where the flame lands, and the foe left burning; a pile of flames landing together shows it once
							slot, shown := g.slotOf(foe), false
							for _, e := range events {
								shown = shown || (e.T == "ghostburst" && e.S == slot)
							}
							if !shown {
								events = append(events, Event{T: "ghostburst", S: slot, X: foe.X, Y: foe.Y, Z: foe.Z, R: gf.Radius * gf.BurstScale})
							}
						}
					}
				}
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballFirebird {
			ev, keep := g.stepFirebird(&b, dt)
			events = append(events, ev...)
			if keep {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballBubble {
			ev, keep := g.stepBubble(&b, dt)
			events = append(events, ev...)
			if keep {
				kept = append(kept, b)
			}
			continue
		}
		if b.K == ballFire {
			if b.HP > 0 {
				fb := g.fireBreathOf(b.Ult)
				x0, y0 := b.X, b.Y
				step := math.Min(fb.Speed*dt, b.Left)
				b.X += b.DX * step
				b.Y += b.DY * step
				b.Left -= step
				// Along the whole step, so a fast fire ball cannot jump over the opponent.
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return fb.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= fb.Radius+rad
				}); ok {
					g.ultNow = b.Ult // a Gigantamax Charizard's fire balls are its ultimate's
					g.hit(foe, fb.Damage)
					g.ultNow = false
					continue
				}
				inside := b.X > 0 && b.X < g.court.Length && b.Y > 0 && b.Y < g.court.Width
				if inside && b.Left > 1e-9 {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballLeaf {
			if b.HP > 0 {
				if b.Wait { // hanging around Chikorita until its delay is up, then it picks its target
					if b.Delay -= dt; b.Delay <= 1e-9 {
						if b.Aimed {
							b.Wait = false
							kept = append(kept, b)
							continue
						}
						foe := g.seenFoeNearTo(b.Owner, b.X, b.Y)
						if foe == nil {
							foe = g.foeNearTo(b.Owner, b.X, b.Y)
						}
						fx, fy := seenSpot(foe)
						dx, dy := fx-b.X, fy-b.Y
						if n := math.Hypot(dx, dy); n > 1e-9 {
							b.DX, b.DY, b.Wait = dx/n, dy/n, false
						} else {
							b.DX, b.DY, b.Wait = float64(g.P[b.Owner].FX), float64(g.P[b.Owner].FY), false
							b.DX, b.DY = b.DX/math.Hypot(b.DX, b.DY), b.DY/math.Hypot(b.DX, b.DY)
						}
					}
					kept = append(kept, b)
					continue
				}
				x0, y0 := b.X, b.Y
				b.X += b.DX * rl.Speed * dt
				b.Y += b.DY * rl.Speed * dt
				if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
					return rl.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= rl.Radius+rad
				}); ok {
					g.hit(foe, rl.Damage)
					events = append(events, Event{T: "leaf", X: foe.X, Y: foe.Y})
					continue
				}
				if b.X > 0 && b.X < g.court.Length && b.Y > 0 && b.Y < g.court.Width {
					kept = append(kept, b)
				}
			}
			continue
		}
		if b.K == ballPhoton || b.K == ballShade || b.K == ballOrb {
			ev, stays := g.stepMewBall(&b, dt, &born)
			events = append(events, ev...)
			if stays {
				kept = append(kept, b)
			}
			continue
		}
		boom := b.HP <= 0 // shot down where it is
		if !boom {
			x0, y0 := b.X, b.Y
			b.X += b.DX * bc.Speed * dt
			b.Y += b.DY * bc.Speed * dt
			if b.X <= 0 || b.X >= g.court.Length || b.Y <= 0 || b.Y >= g.court.Width {
				b.X = math.Min(math.Max(b.X, 0), g.court.Length)
				b.Y = math.Min(math.Max(b.Y, 0), g.court.Width)
				boom = true
			}
			// Along the whole step, so a fast ball cannot jump over the opponent between two ticks.
			// Outside the ball's heights it flies past the opponent.
			if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
				return bc.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= bc.Radius+rad
			}); ok {
				b.X, b.Y = closestOnSegment(foe.X, foe.Y, x0, y0, b.X, b.Y) // it blows up where it met the opponent
				g.hit(foe, bc.ContactDamage)                                // the ball itself hurts, then the blast does
				boom = true
			}
		}
		if !boom {
			kept = append(kept, b)
			continue
		}
		events = append(events, Event{T: "explode", X: b.X, Y: b.Y, R: bc.ExplosionRadius})
		blasts = append(blasts, blast{b.X, b.Y})
		for _, j := range g.foes(b.Owner) { // the blast hurts every foe in it
			if foe := &g.P[j]; bc.Reach.hits(foe) && math.Hypot(foe.X-b.X, foe.Y-b.Y) <= bc.ExplosionRadius+g.radius(j) {
				g.hit(foe, bc.ExplosionDamage)
				g.paralyze(foe)
				g.knockBack(b.X, b.Y, foe, bc.Knockback, b.DX, b.DY)
			}
		}
	}
	for k := range born { // a ball born this tick starts where it is: clashBalls sweeps from (X0, Y0)
		born[k].X0, born[k].Y0 = born[k].X, born[k].Y
	}
	g.Balls = append(kept, born...)
	g.clashBalls()
	g.grindPillars(dt)
	// The blast burns the fire balls near it; they are gone on the next step.
	for _, e := range blasts {
		for j := range g.Balls {
			if b := &g.Balls[j]; b.K != ballElectro && math.Hypot(b.X-e.x, b.Y-e.y) <= bc.ExplosionRadius+g.ballRadius(b) {
				b.HP -= bc.ExplosionDamage
			}
		}
	}
	return events
}

// ballDamage is what a projectile takes off another projectile it runs into: the damage it would do to a body.
func (g *Game) ballDamage(b *Ball) int {
	switch b.K {
	case ballFire:
		return g.fireBreathOf(b.Ult).Damage
	case ballBubble:
		return g.cfg.Magikarp.BubbleBeam.Damage
	case ballFirebird:
		return g.cfg.Charizard.Gigantamax.Inferno.BallDamage
	case ballLeaf:
		return g.cfg.Chikorita.RazorLeaf.Damage
	case ballPhoton:
		return g.cfg.Mew.Photon.Damage
	case ballShade:
		return g.cfg.Mew.Teleport.Damage
	case ballOrb:
		if b.Phase != orbRecall && b.Phase != orbArc {
			return 0 // an orb on the ground hurts nothing
		}
		return g.cfg.Mew.Orb.Damage
	case ballPillar, ballStone, ballRock:
		return pillarBlock
	case ballFist:
		return g.brawler(b.Owner).CometPunch.Damage
	case ballGhost:
		return g.ghostFireOf(b.Ult).Damage
	case ballNote:
		return 0 // a note hurts nothing, not even another projectile
	case ballVolt:
		return g.cfg.Pichu.ThousandVolt.ContactDamage
	case ballShadow:
		return g.cfg.Gengar.ShadowBall.Damage
	case ballClone:
		return 0 // a clone hurts nothing, not even a projectile
	case ballWater:
		return ballDamageOf(b.Clone, g.cfg.Greninja.Shuriken.Damage, g.cfg.Greninja.Shuriken.CloneDamage)
	case ballGiantStar:
		return ballDamageOf(b.Clone, g.cfg.Greninja.GiantShuriken.ContactDamage, g.cfg.Greninja.GiantShuriken.CloneContactDamage)
	case ballArrow:
		return g.cfg.Rowlet.Arrows.Damage
	case ballSlash:
		return g.cfg.Rowlet.Tailwind.Slash.Damage
	case ballTornado:
		return g.cfg.Rowlet.Tornado.SpinDamage
	}
	return g.cfg.Pichu.ElectroBall.ContactDamage
}

// solid is whether a ball is a standing obstacle (a pillar, a stone or a rock of the court), which other balls and tornadoes pass through.
func solid(k int) bool { return k == ballPillar || k == ballStone || k == ballRock }

// clashBalls makes projectiles of opposite owners hurt each other: each takes the other's damage off its HP. A
// fire ball or leaf that runs out of HP is gone at once; an Electro Ball that does explodes on the next step, like
// when a skill shoots it down. The check follows each pair's relative motion over the whole step, so two fast
// projectiles cannot pass through each other between two ticks, and every pair is judged on the HP they had when
// the step began, so the result does not depend on their order in the list. A leaf still hanging around
// Chikorita has not been shot yet and clashes with nothing.
func (g *Game) clashBalls() {
	hurt := make([]int, len(g.Balls))
	burst := make([]bool, len(g.Balls)) // an Electro Ball and a Shadow Ball that meet set each other off at once, whatever HP they have
	type shove struct {
		ball       int
		fx, fy, by float64
	}
	var shoves []shove // a fist pushing a projectile back, applied once every clash is judged
	for i := range g.Balls {
		a := &g.Balls[i]
		if a.HP <= 0 || a.Wait {
			continue
		}
		for j := i + 1; j < len(g.Balls); j++ {
			b := &g.Balls[j]
			if b.HP <= 0 || b.Wait || g.side(a.Owner) == g.side(b.Owner) || (solid(a.K) && (solid(b.K) || b.K == ballTornado)) || (a.K == ballTornado && solid(b.K)) || (a.K == ballVolt && solid(b.K)) || (solid(a.K) && b.K == ballVolt) { // (a bolt wears a solid down itself, in stepVoltBolt)
				continue
			}
			// b stands still at its start; a moves by the difference of their moves.
			rx, ry := (a.X-a.X0)-(b.X-b.X0), (a.Y-a.Y0)-(b.Y-b.Y0)
			if segDist(b.X0, b.Y0, a.X0, a.Y0, a.X0+rx, a.Y0+ry) <= g.ballRadius(a)+g.ballRadius(b) {
				hurt[i] += g.ballDamage(b)
				hurt[j] += g.ballDamage(a)
				if (a.K == ballElectro && b.K == ballShadow) || (a.K == ballShadow && b.K == ballElectro) {
					burst[i], burst[j] = true, true
				}
				for _, p := range [2][2]*Ball{{a, b}, {b, a}} {
					if fist, other := p[0], p[1]; fist.K == ballFist && other.K != ballFist && !solid(other.K) {
						idx := j
						if other == a {
							idx = i
						}
						if by := g.fistShove(fist, other); by > 0 {
							shoves = append(shoves, shove{idx, fist.X, fist.Y, by})
						}
					}
				}
			}
		}
	}
	for _, s := range shoves {
		b := &g.Balls[s.ball]
		b.X, b.Y = g.pushedAway(b.X, b.Y, s.fx, s.fy, s.by, b.DX, b.DY)
	}
	kept := g.Balls[:0]
	for i, b := range g.Balls {
		b.HP -= hurt[i]
		if burst[i] {
			b.HP = 0 // both burst on the next step, where they are
		}
		if b.HP <= 0 && b.K != ballElectro && b.K != ballShadow && b.K != ballGiantStar && hurt[i] > 0 { // an Electro Ball or a Shadow Ball that is shot down bursts on the next step
			continue
		}
		kept = append(kept, b)
	}
	g.Balls = kept
}

// fistShove is how far a Comet Punch fist pushes an opponent's projectile that it meets: `ball_knockback` times the share
// of the fist's mass the projectile does not have, so one as heavy as the fist is not moved at all.
func (g *Game) fistShove(fist, ball *Ball) float64 {
	cp := g.brawler(fist.Owner).CometPunch
	if cp.Mass <= 0 {
		return 0
	}
	return cp.BallKnockback * math.Max(0, cp.Mass-g.ballMass(ball)) / cp.Mass
}

// stepCharizard runs Charizard's three skills.
//
// Fly: the space bar lifts it to fly.height for fly.duration seconds; it only moves faster (fly.speed), and
// each skill's min_height / max_height decide whether it still reaches it. Its cooldown starts when it has landed.
//
// Fire Breath: for `duration` seconds it breathes `quantity` fire balls, evenly spaced, each aimed at where
// the opponent stands when it leaves the mouth, then turned by a random angle within +-random_offset_angle.
// Charizard can walk or fly meanwhile.
//
// Seismic Toss: it runs `length` along the aim at `speed`. A body the run touches (radius) is caught: Charizard
// carries it up `high` and slams it down, where it takes `damage`.
func (g *Game) stepCharizard(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	cz := g.charizardP(p) // the Gigantamax Charizard has its own numbers
	if p.gigantamax() {
		defer g.ultimateDamage()() // everything it does while it is Gigantamax is its ultimate's
	}
	stunned := p.FrozenT > 0 || p.Held // in is already empty then; this only stops new skills
	tick := func(v *float64) {
		if *v > 0 {
			if *v -= dt; *v < 1e-9 {
				*v = 0
			}
		}
	}
	tick(&p.FlyCD)
	tick(&p.InfT)
	tick(&p.BreathCD)
	tick(&p.TossCD)

	// ---- Fly ----
	rise := cz.Fly.Height / flyRiseTime
	if p.gigantamax() { // the Gigantamax Charizard does not fly: the main button calls the bird of fire
		if in.Skill && p.FlyCD == 0 && p.InfT == 0 && p.Z == 0 && p.TossPhase == tossNone && !stunned {
			if g.spotCast(i, in, cz.Inferno.AimRange) {
				g.startInferno(i, cz.Inferno)
			}
		}
	} else if in.Skill && p.FlyT == 0 && p.FlyCD == 0 && p.Z == 0 && p.TossPhase == tossNone && !stunned {
		p.FlyT = cz.Fly.Duration
	}
	if p.TossPhase == tossNone {
		if p.FlyT > 0 {
			if p.FlyT -= dt; p.FlyT < 1e-9 {
				p.FlyT = 0
			}
			if !p.Held && !p.airborne() { // thrown up (or caught) by a foe: the height is theirs to set, not the flight's
				p.Z = math.Min(p.Z+rise*dt, cz.Fly.Height)
			}
		} else if p.Z > 0 && !p.Held && !p.airborne() { // coming down from a flight, and only that: a body thrown up by a foe comes down by the foe's skill, with no ring of fire balls
			if p.Z -= rise * dt; p.Z <= 1e-9 {
				p.Z, p.FlyCD = 0, cz.Fly.Cooldown
				g.flyRing(i)
			}
		}
	}

	// ---- Fire Breath ----
	fb := cz.FireBreath
	if ax, ay, aimed := g.handAim(i, in); in.Fire && aimed && p.BreathT == 0 && p.BreathCD == 0 && p.TossPhase == tossNone && !stunned {
		p.SprayDX, p.SprayDY, p.SprayFixed = ax, ay, dragged(in)
		p.BreathT, p.BreathLeft, p.BreathN, p.BreathCD = fb.Duration, fb.Duration, 0, fb.Cooldown
	}
	if p.BreathT > 0 {
		if p.BreathT -= dt; p.BreathT < 1e-9 {
			p.BreathT = 0
		}
		due := fb.Quantity // all of them once the time is up
		if p.BreathT > 0 {
			due = int(float64(fb.Quantity)*(1-p.BreathT/p.BreathLeft) + 1e-9)
		}
		for ; p.BreathN < due; p.BreathN++ {
			a := (g.rng.Float64()*2 - 1) * fb.RandomOffsetAngle * math.Pi / 180
			ux, uy := g.sprayDir(i, &p.SprayDX, &p.SprayDY, p.SprayFixed)
			ux, uy = ux*math.Cos(a)-uy*math.Sin(a), ux*math.Sin(a)+uy*math.Cos(a)
			off := g.radius(i) + fb.Radius + 1 // starts just clear of Charizard's body
			g.Balls = append(g.Balls, Ball{K: ballFire, Owner: i, Left: fb.Length, X: p.X + ux*off, Y: p.Y + uy*off, DX: ux, DY: uy, HP: fb.HP, Ult: p.gigantamax()})
		}
	}

	// ---- Seismic Toss ----
	ts := cz.SeismicToss
	g.stepShowerWindup(i, dt)
	if p.gigantamax() { // Meteor Shower takes the Seismic Toss's button
		if ax, ay, aimed := g.handAim(i, in); in.Toss && aimed && p.TossPhase == tossNone && p.TossCD == 0 && !stunned && p.InfT == 0 && p.MetT == 0 && p.Z == 0 {
			g.startShower(i, ax, ay)
		}
	} else if in.Toss && p.TossPhase == tossNone && p.TossCD == 0 && !stunned && p.InfT == 0 {
		// It may start in the air: the flight ends there and the run goes on at that height; the flight cooldown
		// starts when Charizard is back on the ground.
		p.TossAir, p.FlyT = p.Z > 0, 0
		p.TossPhase, p.TossLeft, p.TossCD = tossDash, ts.Length, ts.Cooldown
		p.TossDX, p.TossDY = p.AimX, p.AimY
		p.BreathT = 0 // it is all fire on the run: the breath stops
	}
	switch p.TossPhase {
	case tossDash:
		step := math.Min(ts.Speed*dt, p.TossLeft)
		x0, y0 := p.X, p.Y
		p.X = math.Min(math.Max(p.X+p.TossDX*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.TossDY*step, 0), g.court.Width)
		p.TossLeft -= step
		// A ground attack like the punch: it misses an opponent who is in the air. Tested along the whole step.
		for _, j := range g.foes(i) {
			if foe := &g.P[j]; ts.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= ts.Radius+g.radius(j) {
				events = append(events, g.contact(i, j, ts.Mass)...)
				break // it catches one
			}
		}
		if p.TossPhase == tossDash && p.TossLeft < 1e-9 {
			p.TossPhase = tossNone // missed
		}
	case tossRise:
		p.Z = math.Min(p.Z+ts.Speed*dt, ts.High)
		if p.Z >= ts.High {
			p.TossPhase = tossFall
		}
	case tossFall:
		if p.Z -= ts.Speed * dt; p.Z <= 1e-9 {
			p.Z, p.TossPhase = 0, tossNone
			if p.TossAir {
				p.FlyCD = cz.Fly.Cooldown
			}
			caught := &g.P[g.tossVictim(i)]
			g.hit(caught, ts.Damage)
			caught.Held, caught.Z = false, 0
			events = append(events, Event{T: "slam", X: caught.X, Y: caught.Y, R: ts.Radius}) // the same shock as Snorlax's landing
			if ts.FireRadius > 0 && ts.FireDuration > 0 {
				g.Fires = append(g.Fires, FireZone{Owner: i, X: caught.X, Y: caught.Y, R: ts.FireRadius, Left: ts.FireDuration, Ult: p.gigantamax()})
				if over := len(g.Fires) - maxFires; over > 0 {
					g.Fires = g.Fires[over:]
				}
			}
		}
	}
	if caught := &g.P[g.tossVictim(i)]; caught.Held && (p.TossPhase == tossRise || p.TossPhase == tossFall) { // the caught body hangs in front of Charizard
		off := g.radius(i) + g.radius(g.tossVictim(i))
		caught.X = math.Min(math.Max(p.X+p.TossDX*off, 0), g.court.Length)
		caught.Y = math.Min(math.Max(p.Y+p.TossDY*off, 0), g.court.Width)
		caught.Z = p.Z
	}
	return events
}

// stepChikorita runs Chikorita's Leaf Slash: a hop the way it walks (nothing happens when it lands), then
// `slashes` swings of the leaf, alternating upper-left to lower-right and upper-right to lower-left. During a
// swing it moves slash_step the way the player holds the stick (it stays where it is with no stick: it does not
// go for the opponent by itself), and at the middle of the swing the blade hits anyone in reach within slash_radius.
func (g *Game) stepChikorita(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	ls := g.cfg.Chikorita.LeafSlash
	if p.LeafCD > 0 {
		if p.LeafCD -= dt; p.LeafCD < 1e-9 {
			p.LeafCD = 0
		}
	}
	if in.Skill && p.LeafPhase == leafNone && !p.vineBusy() && p.LeafCD == 0 && p.FrozenT == 0 && !p.Held {
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		n := math.Hypot(dx, dy)
		p.LeafDX, p.LeafDY = dx/n, dy/n
		p.LeafPhase, p.LeafT, p.LeafK, p.LeafN, p.LeafCD = leafHop, ls.JumpDuration, 0, 0, ls.Cooldown
	}
	switch p.LeafPhase {
	case leafHop:
		step := math.Min(dt, p.LeafT) // the last step is clipped so the distance is exact
		v := ls.JumpDistance / ls.JumpDuration
		p.X = math.Min(math.Max(p.X+p.LeafDX*v*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.LeafDY*v*step, 0), g.court.Width)
		if p.LeafT -= step; p.LeafT < 1e-9 {
			p.Z, p.LeafPhase, p.LeafT, p.LeafK, p.LeafHit = 0, leafSlash, ls.SlashInterval, 0, false
			break
		}
		u := 1 - p.LeafT/ls.JumpDuration
		p.LeafK, p.Z = u, 4*ls.JumpHeight*u*(1-u) // a parabola peaking at jump_height
	case leafSlash:
		if dx, dy := float64(in.DX), float64(in.DY); dx != 0 || dy != 0 { // the way the player pushes the stick, as far as a swing carries it
			// A swing's time carries over into the next tick, so only the very last tick is clipped: the swings add
			// up to exactly slashes x slash_step.
			used := dt
			if p.LeafN == ls.Slashes-1 {
				used = math.Min(dt, p.LeafT)
			}
			adv := ls.SlashStep * used / ls.SlashInterval
			n := math.Hypot(dx, dy)
			p.X = math.Min(math.Max(p.X+dx/n*adv, 0), g.court.Length)
			p.Y = math.Min(math.Max(p.Y+dy/n*adv, 0), g.court.Width)
		}
		p.LeafT -= dt
		p.LeafK = math.Min(math.Max(1-p.LeafT/ls.SlashInterval, 0), 1)
		if !p.LeafHit && p.LeafK >= 0.5 {
			p.LeafHit = true
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; ls.Reach.hits(foe) && dist(p, foe) <= ls.SlashRadius+g.radius(j) {
					g.hit(foe, ls.Damage)
					events = append(events, Event{T: "leaf", X: foe.X, Y: foe.Y})
				}
			}
			g.hurtClones(i, ls.Reach, ls.Damage, circle(p.X, p.Y, ls.SlashRadius))
		}
		if p.LeafT < 1e-9 {
			if p.LeafN++; p.LeafN >= ls.Slashes {
				p.LeafPhase, p.LeafK, p.LeafN = leafNone, 0, 0
			} else {
				p.LeafT += ls.SlashInterval
				p.LeafHit = false
			}
		}
	}
	events = append(events, g.stepChikoritaVines(i, in, dt)...)
	return events
}

// stepChikoritaVines runs Chikorita's two small skills: the Razor Leaf cast and the Vine Whip swing.
func (g *Game) stepChikoritaVines(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	rl, vw := g.cfg.Chikorita.RazorLeaf, g.cfg.Chikorita.VineWhip
	ready := p.LeafPhase == leafNone && !p.vineBusy() && p.Z == 0 && p.FrozenT == 0 && !p.Held
	for _, cd := range []*float64{&p.RazorCD, &p.VineCD} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}

	// ---- Razor Leaf: the leaves are scattered at once and wait for their own delay ----
	if ax, ay, aimed := g.handAim(i, in); in.Razor && aimed && ready && p.RazorCD == 0 {
		p.RazorCD = rl.Cooldown
		near := g.radius(i) + rl.Radius // not inside the body
		for n := 0; n < rl.Count; n++ {
			a := g.rng.Float64() * 2 * math.Pi
			d := near + g.rng.Float64()*math.Max(rl.ScatterRadius-near, 0)
			g.Balls = append(g.Balls, Ball{
				K: ballLeaf, Owner: i, Wait: true, HP: rl.LeafHP,
				DX: ax, DY: ay, Aimed: dragged(in),
				X:     math.Min(math.Max(p.X+math.Cos(a)*d, 0), g.court.Length),
				Y:     math.Min(math.Max(p.Y+math.Sin(a)*d, 0), g.court.Width),
				Delay: rl.MinDelay + g.rng.Float64()*(rl.MaxDelay-rl.MinDelay),
			})
		}
	}

	// ---- Vine Whip: two vines swing in from either side of the aim and meet on it ----
	if vx, vy, seen := g.handAim(i, in); in.Vine && seen && ready && p.VineCD == 0 {
		p.VineChargeT, p.VineHit, p.VineCD = vw.ChargeDuration, false, vw.Cooldown
		p.VineX, p.VineY = vx, vy // the way the player chose when it was cast (see Input.CastX), or at the foe in sight
		if p.VineChargeT == 0 {
			p.VineT, p.VineA = vw.SweepDuration, vw.SweepAngle
		}
	}
	if p.VineChargeT > 0 { // unfurling: rooted, and the aim is already locked
		if p.VineChargeT -= dt; p.VineChargeT < 1e-9 {
			p.VineChargeT = 0
			p.VineT, p.VineA = vw.SweepDuration, vw.SweepAngle
		}
	}
	if p.VineT > 0 {
		prev := p.VineA
		if p.VineT -= dt; p.VineT < 1e-9 {
			p.VineT, p.VineRecT = 0, vw.RechargeDuration
		}
		p.VineA = vw.SweepAngle * p.VineT / vw.SweepDuration
		// The vines are mirror images, so one test along the swept angles of each covers both. Whichever touches
		// first hurts and binds; a second touch in the same swing does not.
		for _, j := range g.foes(i) {
			other := &g.P[j]
			reach, w := vw.Length+g.radius(j), vw.Width+2*g.radius(j)
			if !p.VineHit && vw.Reach.hits(other) &&
				(sweepHits(p, other, p.VineX, p.VineY, prev, p.VineA, reach, w) || sweepHits(p, other, p.VineX, p.VineY, -p.VineA, -prev, reach, w)) {
				p.VineHit = true
				g.hit(other, vw.Damage)
				other.BoundT, other.BoundWater = math.Max(other.BoundT, vw.BindDuration), false
				events = append(events, Event{T: "leaf", X: other.X, Y: other.Y})
			}
			g.hurtClones(i, vw.Reach, vw.Damage, func(x, y, r float64) bool { // a clone in the swept fan is cut
				o, reach, w := &Player{X: x, Y: y}, vw.Length+r, vw.Width+2*r
				return sweepHits(p, o, p.VineX, p.VineY, prev, p.VineA, reach, w) || sweepHits(p, o, p.VineX, p.VineY, -p.VineA, -prev, reach, w)
			})
		}
	}
	if p.VineRecT > 0 && p.VineT == 0 {
		if p.VineRecT -= dt; p.VineRecT < 1e-9 {
			p.VineRecT = 0
		}
	}
	return events
}

// vineBusy is whether Chikorita is anywhere in a Vine Whip: unfurling, swinging or pulling the vines back.
func (p *Player) vineBusy() bool { return p.VineChargeT > 0 || p.VineT > 0 || p.VineRecT > 0 }

// dropLeaf stops a Leaf Slash in progress (Chikorita was frozen or caught): it comes straight down.
func (g *Game) dropLeaf(i int) {
	p := &g.P[i]
	if p.LeafPhase == leafNone {
		return
	}
	if p.LeafPhase == leafHop {
		p.Z = 0
	}
	p.LeafPhase, p.LeafK, p.LeafN = leafNone, 0, 0
}

// tossVictim is the slot Charizard i has caught in its Seismic Toss.
func (g *Game) tossVictim(i int) int {
	if f := g.P[i].TossFoe; f > 0 {
		return f - 1
	}
	return g.nearestFoe(i)
}

// dropToss lets go of a caught opponent: Charizard was frozen (or caught itself) mid-toss. The opponent falls
// where it is, unhurt.
func (g *Game) dropToss(i int) {
	p := &g.P[i]
	if p.TossPhase == tossNone {
		return
	}
	if caught := &g.P[g.tossVictim(i)]; p.TossPhase != tossDash && caught.Held {
		caught.Held, caught.Z = false, 0
	}
	if p.TossPhase != tossDash {
		p.Z = 0
		if p.TossAir {
			p.FlyCD = g.charizardP(p).Fly.Cooldown
		}
	}
	p.TossPhase = tossNone
}

// runningMass is the mass of the attack player j is in the middle of running into things (Volt Tackle, Ice Punch
// or Seismic Toss dash), if any.
func (g *Game) runningMass(j int) (float64, bool) {
	p := &g.P[j]
	switch {
	case p.Kind == pichu && p.DashT > 0:
		return g.cfg.Pichu.VoltTackle.Mass, true
	case p.Kind == snorlax && p.PunchLeft > 0:
		return g.cfg.Snorlax.IcePunch.Mass, true
	case p.Kind == charizard && p.TossPhase == tossDash:
		return g.charizardP(p).SeismicToss.Mass, true
	}
	return 0, false
}

// contact resolves player i's running attack (of this mass) touching foe j. If j is running
// an attack of its own, the heavier mass wins: it lands, and the lighter attack is cut short and does nothing.
// Equal masses cancel each other.
func (g *Game) contact(i, j int, mass float64) []Event {
	mj, clash := g.runningMass(j)
	switch {
	case !clash:
		return g.land(i, j)
	case mj > mass:
		g.cut(i)
		return g.land(j, i)
	case mj < mass:
		g.cut(j)
		return g.land(i, j)
	}
	g.cut(i)
	g.cut(j)
	return nil
}

// cut stops the running attack of player i.
func (g *Game) cut(i int) {
	p := &g.P[i]
	switch p.Kind {
	case pichu:
		if p.VoltTailT > 0 {
			p.Z = 0 // the Iron Tail hop is cut: it drops back to the ground
		}
		p.DashT, p.VoltTailT = 0, 0
	case snorlax:
		p.PunchLeft, p.PunchRecover = 0, g.cfg.Snorlax.IcePunch.RechargeDuration
	case charizard:
		p.TossPhase, p.TossLeft = tossNone, 0 // in the air it comes down through the fly code
	}
}

// land applies the effect of player w's running attack on victim v: a paralyzing hit, a freezing hit or a catch.
func (g *Game) land(w, v int) []Event {
	p, victim := &g.P[w], &g.P[v]
	switch p.Kind {
	case pichu:
		vt := g.cfg.Pichu.VoltTackle
		p.VoltHit = true
		g.hit(victim, vt.Damage)
		g.paralyze(victim)
		ev := Event{T: "paralyze", X: victim.X, Y: victim.Y, R: vt.Radius}      // where it was struck
		g.knockBack(victim.X, victim.Y, victim, vt.Knockback, p.DashX, p.DashY) // shoved the way the dash goes
		return []Event{ev}
	case snorlax:
		ip := g.cfg.Snorlax.IcePunch
		p.PunchHit = true
		g.hit(victim, ip.Damage)
		if !g.freeze(victim, ip.FreezeDuration) {
			return nil
		}
		return []Event{{T: "freeze", X: victim.X, Y: victim.Y}}
	case charizard:
		victim.Held, victim.VZ = true, 0
		p.TossPhase, p.TossFoe = tossRise, v+1
	}
	return nil
}

// closestOnSegment is the point of the segment (x0, y0)-(x1, y1) nearest to (px, py).
func closestOnSegment(px, py, x0, y0, x1, y1 float64) (float64, float64) {
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = math.Min(math.Max(((px-x0)*dx+(py-y0)*dy)/l2, 0), 1)
	}
	return x0 + t*dx, y0 + t*dy
}

// segDist is how far the point (px, py) is from the segment (x0, y0)-(x1, y1).
func segDist(px, py, x0, y0, x1, y1 float64) float64 {
	cx, cy := closestOnSegment(px, py, x0, y0, x1, y1)
	return math.Hypot(px-cx, py-cy)
}

// maxFires bounds the burning ground on the court (the oldest goes out first).
const maxFires = 20

// flyRing is the ring of fire balls Charizard breathes out when it lands from a flight.
func (g *Game) flyRing(i int) {
	p := &g.P[i]
	cz := g.charizardP(p)
	fly, fb := cz.Fly, cz.FireBreath
	off := g.radius(i) + fb.Radius + 1 // starts just clear of the body
	for n := 0; n < fly.RingCount; n++ {
		a := 2 * math.Pi * float64(n) / float64(fly.RingCount)
		ux, uy := math.Cos(a), math.Sin(a)
		g.Balls = append(g.Balls, Ball{K: ballFire, Owner: i, Left: fly.RingLength, X: p.X + ux*off, Y: p.Y + uy*off, DX: ux, DY: uy, HP: fb.HP, Ult: p.gigantamax()})
	}
}

// tickFires burns the opponent standing in a fire zone and lets the zones burn out.
func (g *Game) tickFires(dt float64) {
	kept := g.Fires[:0]
	for _, z := range g.Fires {
		ts := g.cfg.Charizard.SeismicToss
		if z.Inf { // lit by the bird of fire: its own numbers
			in := g.cfg.Charizard.Gigantamax.Inferno
			ts.FireMaxHeight, ts.FireDamage, ts.FireInterval = in.FireMaxHeight, in.FireDamage, in.FireInterval
		}
		if z.HitCD > 0 {
			z.HitCD -= dt
		}
		if z.HitCD <= 1e-9 { // the whole side the fire was lit against burns while it stands in it
			burnt := false
			for _, j := range g.foes(z.Owner) {
				if foe := &g.P[j]; foe.Z >= 0 && foe.Z <= ts.FireMaxHeight && math.Hypot(foe.X-z.X, foe.Y-z.Y) <= z.R+g.radius(j) {
					g.ultNow = z.Ult // a Gigantamax Charizard's burning ground is its ultimate's
					g.hit(foe, ts.FireDamage)
					g.ultNow = false
					burnt = true
				}
			}
			if g.hurtClones(z.Owner, Reach{MinHeight: 0, MaxHeight: ts.FireMaxHeight}, ts.FireDamage, circle(z.X, z.Y, z.R)) {
				burnt = true // a clone standing in the fire burns too
			}
			if burnt {
				z.HitCD = ts.FireInterval
			}
		}
		if z.Left -= dt; z.Left > 1e-9 {
			kept = append(kept, z)
		}
	}
	g.Fires = kept
}

// ballDamageOf is the damage of a Greninja projectile: the clone's own number if a clone threw it.
func ballDamageOf(clone bool, body, cl int) int {
	if clone {
		return cl
	}
	return body
}
