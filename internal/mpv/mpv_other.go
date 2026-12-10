//go:build !windows

package mpv

// Player is a stand-in off Windows; there is no embedded player.
type Player struct{ H uintptr }

func NewPlayer(wid uintptr) (*Player, error)        { return &Player{H: 1}, nil }
func (p *Player) Opt(k, v string)                   {}
func (p *Player) Set(k, v string)                   {}
func (p *Player) Get(k string) string               { return "" }
func (p *Player) Float(k string) float64            { return 0 }
func (p *Player) Bool(k string) bool                { return false }
func (p *Player) Cmd(args ...string) int            { return -1 }
func (p *Player) Load(url string, startSec float64) {}
func (p *Player) TogglePause()                      {}
func (p *Player) Seek(d float64)                    {}
func (p *Player) SeekTo(t float64)                  {}
func (p *Player) Destroy()                          { p.H = 0 }

func (p *Player) Closed() bool      { return false }
func (p *Player) SetTitle(t string) {}
func SetView(v uintptr)             {}
