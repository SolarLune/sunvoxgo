package sunvoxgo

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/solarlune/sunvoxgo/lib"
)

const (
	InitFlagNoDebugOutput = 1 << iota
	InitFlagUserAudioCallback
	InitFlagAudioInt16
	InitFlagAudioFloat32
	InitFlagOneThread
)

const (
	ModuleFlagExists = 1 << iota
	ModuleFlagGenerator
	ModuleFlagEffect
	ModuleFlagMute
	ModuleFlagSolo
	ModuleFlagBypass
)

const (
	NoteCommandNoteOff     = 128 + iota
	NoteCommandAllNotesOff // send "note off" to all modules;
	NoteCommandCleanSynths // stop all modules - clear their internal buffers and put them into standby mode;
	NoteCommandStop
	NoteCommandPlay
	NoteCommandSetPitch    // set the pitch specified in column XXYY, where 0x0000 - highest possible pitch, 0x7800 - lowest pitch (note C0); one semitone = 0x100;
	NoteCommandCleanModule // stop the module - clear its internal buffers and put it into standby mode.
)

type InitConfig struct {
	SampleRate  int
	Flags       uint32
	ExtraString string
}

func NewInitConfig() *InitConfig {
	return &InitConfig{}
}

// The preferred buffer size to initialize the engine with; note that the engine may not be able to initialize with this exact buffer size.
func (i *InitConfig) WithBuffer(bufferSize int) *InitConfig {
	if len(i.ExtraString) > 0 {
		i.ExtraString += "|"
	}
	i.ExtraString += "buffer=" + strconv.Itoa(bufferSize)
	return i
}

// The audio driver to be used; can be something like pulse or alsa on Linux, dsound, mmsound, asio, or maybe sdl on Windows?
func (i *InitConfig) WithAudioDriver(driverName string) *InitConfig {
	if len(i.ExtraString) > 0 {
		i.ExtraString += "|"
	}
	i.ExtraString += "audiodriver=" + driverName
	return i
}

// Set the audio driver to be used to Jack on Linux.
// Doesn't do anything on other OSes.
func (i *InitConfig) WithAudioDriverLinuxJack() *InitConfig {
	if runtime.GOOS == "linux" {
		if len(i.ExtraString) > 0 {
			i.ExtraString += "|"
		}
		i.ExtraString += "audiodriver=jack"
	}
	return i
}

// Set the audio driver to be used to Pipewire on Linux.
// Doesn't do anything on other OSes.
func (i *InitConfig) WithAudioDriverLinuxPipewire() *InitConfig {
	if runtime.GOOS == "linux" {
		if len(i.ExtraString) > 0 {
			i.ExtraString += "|"
		}
		i.ExtraString += "audiodriver=pipewire"
	}
	return i
}

// Set the audio driver to be used to SDL on any OSes that support it.
func (i *InitConfig) WithAudioDriverSDL() *InitConfig {
	if len(i.ExtraString) > 0 {
		i.ExtraString += "|"
	}
	i.ExtraString += "audiodriver=sdl"
	return i
}

// Set the audio driver to be used to PulseAudio on Linux.
// Doesn't do anything on other OSes.
func (i *InitConfig) WithAudioDriverLinuxPulseAudio() *InitConfig {
	if runtime.GOOS == "linux" {
		if len(i.ExtraString) > 0 {
			i.ExtraString += "|"
		}
		i.ExtraString += "audiodriver=pulse"
	}
	return i
}

// The device to be used; something like "hw:0,0" on Linux for the first audio device
func (i *InitConfig) WithDevice(deviceName string) *InitConfig {
	if len(i.ExtraString) > 0 {
		i.ExtraString += "|"
	}
	i.ExtraString += "audiodevice=" + deviceName
	return i
}

// WithSampleRate sets the sample rate of the configuration to the specified value.
func (i *InitConfig) WithSampleRate(sampleRate int) *InitConfig {
	i.SampleRate = sampleRate
	return i
}

func (i *InitConfig) WithFlag(flag uint32) *InitConfig {
	i.Flags += flag
	return i
}

func (i *InitConfig) WithNoDebug() *InitConfig {
	i.Flags += InitFlagNoDebugOutput
	return i
}

// TODO: Maybe replace all ints with int32s for functions below?

/*
Init initializes the Sunvox engine.

Arguments:

config - string with additional configuration in the following format: "option_name=value|option_name=value"; or NULL for auto config;

example: "buffer=1024|audiodriver=alsa|audiodevice=hw:0,0";

sample_rate - desired sample rate (Hz); min - 44100; the actual rate may be different, if SV_INIT_FLAG_OFFLINE is not set;

channels - only 2 supported now;

flags - set of flags SV_INIT_FLAG_*;

Returns the version or an error string otherwise
*/
var initEngine func(config string, sampleRate int, flags uint32) int32
var deinitEngine func() int32

// Opens a project slot; any number from 0 to 15 (that hasn't been used before).
var openSlot func(projectNum int) int32
var closeSlot func(projectNum int) int32

// Returns the sample rate or an error code if negative.
var getSampleRate func() int32

// Loads a file from a given path. Success is 0, negative is an error code.
var loadFile func(slotNum int, fp string) int32

// Loads a Sunvox file from memory. Success is 0, negative is an error code.
var loadFileFromMemory func(slotNum int, data []byte, dataSize uint32) int32

// Slot functions

var setSlotVolume func(slotNum int, volume int) int32
var getCurrentLine func(slotNum int) int32
var getCurrentSignalLevel func(slotNum, channel int) uint8 // Ranges from 0 - 255
var getSongName func(slotNum int) string
var setSongName func(slotNum int, name string) int32
var getSongBPM func(slotNum int) int32
var getSongTPL func(slotNum int) int32
var getLengthFrames func(slotNum int) uint32
var getLengthLines func(slotNum int) uint32

var play func(slotNum int) int32
var playFromBeginning func(slotNum int) int32
var pause func(slotNum int) int32
var resume func(slotNum int) int32
var stop func(slotNum int) int32
var rewind func(slotNum int, lineNum int) int32

var setAutostop func(slotNum int, autoStop int) int32
var getAutostop func(slotNum int) int32
var endOfSong func(slotNum int) int32
var findPattern func(slotNum int, patternName string) int32
var lock func(slotNum int) int32
var unlock func(slotNum int) int32

// Pattern functions

var setPatternXY func(slotNum, patternNum, x, y int) int32
var getNumberOfPatternSlots func(slotNum int) int32          // Number of patterns in the slot (project)
var getPatternX func(slotNum, patternNum int) int32          // Line number of the pattern
var getPatternY func(slotNum, patternNum int) int32          // Y coordinate of the pattern
var getPatternTrackCount func(slotNum, patternNum int) int32 // Number of tracks in the pattern
var getPatternLineCount func(slotNum, patternNum int) int32  // Number of lines in the pattern
var getPatternName func(slotNum, patternNum int) string
var setPatternName func(slotNum, patternNum int, name string) int
var setPatternMute func(slotNum, patternNum, muted int32) int32
var getPatternData func(slotNum, patternNum int) *PatternNoteData

// Module functions

var getNumberOfModuleSlots func(slotNum int) int32 // Number of module slots (not the number of actual modules)
var findModule func(slotNum int, name string) int32
var getModuleFlags func(slotNum, moduleNum int) int32
var getModuleName func(slotNum, moduleNum int) string
var getModuleCtlName func(slotNum, moduleNum, ctrlNum int) string
var getNumberOfModuleCtls func(slotNum, moduleNum int) int32
var connectModule func(slotNum, sourceMod, destMod int) int32
var disconnectModule func(slotNum, sourceMod, destMod int) int32

// scaled:
// 0 - real value (0,1,2...) as it is stored inside the controller; but the value displayed in the program interface may be different - you can use scaled=2 to get the displayed value;
// 1 - scaled (0x0000...0x8000) if the controller type = 0, or the real value if the controller type = 1; this value can be used in the pattern column XXYY;
// 2 - final value displayed in the program interface - in most cases it is identical to the real value (scaled=0), and sometimes it has an additional offset.
var getModuleCtlValue func(slotNum, moduleNum, ctlNum, scaled int) int32
var getModuleCtlMin func(slotNum, moduleNum, ctlNum, scaled int) int32
var getModuleCtlMax func(slotNum, moduleNum, ctlNum, scaled int) int32

// TODO: Implement the below functions
var getModuleFinetuneRelativeNote func(slotNum, moduleNum int) uint32
var setModuleFinetune func(slotNum, moduleNum int, finetune int) int32
var setModuleRelativeNote func(slotNum, moduleNum int, finetune int) int32
var getModuleScope func(slotNum, moduleNum, channelNum int, destinationBuffer uintptr, sampleCount uint32) int32 // Gets the currently playing audio through a module
//

var getTicks func() uint32
var getTicksPerSecond func() uint32

var setModuleCtlValue func(slotNum, moduleNum, ctlNum, val, scaled int) int32

var setEventT func(slotNum, set int, timestamp uint32) int32
var sendEvent func(slotNum, trackNum, note, vel, module, ctl, ctlVal int) int32

// Engine represents the Sunvox music playback engine, and is mainly a collection of channels,
// into which projects can be instantiated or loaded and played back live.
type Engine struct {
	Initialized   bool
	MajorVersion  int
	MinorVersion  int
	MinorVersion2 int

	// channelIndex int
	channels []*Channel // A map of channel indices to Slots, on which one can playback audio.
	libPath  string
}

var engine = &Engine{
	channels: make([]*Channel, 16),
}

// Initializes the Engine using the packaged sunvox dynamic library fileset.
// config is an InitConfig object that controls how the engine is initialized.
func Init(config *InitConfig) (*Engine, error) {
	return InitFromFile("", config)
}

// InitFromFile initializes the Engine using the passed shared library filepath.
// The path is, by default, relative to the executable, in the current working directory.
// config is an InitConfig object that controls how the engine is initialized.
func InitFromFile(libraryPath string, config *InitConfig) (*Engine, error) {

	if libraryPath == "" {
		lf := lib.Load()
		libraryPath = lf.Filepath
		defer lf.Unload() // Defer to unload after initialization
	}

	// If already initialized, return nothing; it can only be running once per process
	if engine.Initialized {
		return engine, nil
	}

	lib, err := loadLibrary(libraryPath)
	if err != nil {
		return nil, err
	}

	purego.RegisterLibFunc(&initEngine, lib, "sv_init")
	purego.RegisterLibFunc(&deinitEngine, lib, "sv_deinit")
	purego.RegisterLibFunc(&openSlot, lib, "sv_open_slot")
	purego.RegisterLibFunc(&closeSlot, lib, "sv_close_slot")
	purego.RegisterLibFunc(&getSampleRate, lib, "sv_get_sample_rate")
	purego.RegisterLibFunc(&loadFile, lib, "sv_load")
	purego.RegisterLibFunc(&loadFileFromMemory, lib, "sv_load_from_memory")
	purego.RegisterLibFunc(&setSlotVolume, lib, "sv_volume")
	purego.RegisterLibFunc(&getCurrentLine, lib, "sv_get_current_line")
	purego.RegisterLibFunc(&getCurrentSignalLevel, lib, "sv_get_current_signal_level")
	purego.RegisterLibFunc(&getSongName, lib, "sv_get_song_name")
	purego.RegisterLibFunc(&setSongName, lib, "sv_set_song_name")
	purego.RegisterLibFunc(&getSongBPM, lib, "sv_get_song_bpm")
	purego.RegisterLibFunc(&getSongTPL, lib, "sv_get_song_tpl")

	purego.RegisterLibFunc(&rewind, lib, "sv_rewind")
	purego.RegisterLibFunc(&play, lib, "sv_play")

	purego.RegisterLibFunc(&playFromBeginning, lib, "sv_play_from_beginning")
	purego.RegisterLibFunc(&pause, lib, "sv_pause")
	purego.RegisterLibFunc(&resume, lib, "sv_resume")
	purego.RegisterLibFunc(&stop, lib, "sv_stop")
	purego.RegisterLibFunc(&getAutostop, lib, "sv_get_autostop")
	purego.RegisterLibFunc(&setAutostop, lib, "sv_set_autostop")
	purego.RegisterLibFunc(&endOfSong, lib, "sv_end_of_song")
	purego.RegisterLibFunc(&findPattern, lib, "sv_find_pattern")
	purego.RegisterLibFunc(&lock, lib, "sv_lock_slot")
	purego.RegisterLibFunc(&unlock, lib, "sv_unlock_slot")
	purego.RegisterLibFunc(&getLengthFrames, lib, "sv_get_song_length_frames")
	purego.RegisterLibFunc(&getLengthLines, lib, "sv_get_song_length_lines")
	purego.RegisterLibFunc(&setEventT, lib, "sv_set_event_t")
	purego.RegisterLibFunc(&sendEvent, lib, "sv_send_event")
	purego.RegisterLibFunc(&getPatternData, lib, "sv_get_pattern_data")

	purego.RegisterLibFunc(&getNumberOfPatternSlots, lib, "sv_get_number_of_patterns")
	purego.RegisterLibFunc(&getPatternX, lib, "sv_get_pattern_x")
	purego.RegisterLibFunc(&getPatternY, lib, "sv_get_pattern_y")
	purego.RegisterLibFunc(&setPatternXY, lib, "sv_set_pattern_xy")
	purego.RegisterLibFunc(&getPatternTrackCount, lib, "sv_get_pattern_tracks")
	purego.RegisterLibFunc(&getPatternLineCount, lib, "sv_get_pattern_lines")
	purego.RegisterLibFunc(&getPatternName, lib, "sv_get_pattern_name")
	purego.RegisterLibFunc(&setPatternName, lib, "sv_set_pattern_name")
	purego.RegisterLibFunc(&setPatternMute, lib, "sv_pattern_mute")

	purego.RegisterLibFunc(&getNumberOfModuleSlots, lib, "sv_get_number_of_modules")
	purego.RegisterLibFunc(&connectModule, lib, "sv_connect_module")
	purego.RegisterLibFunc(&disconnectModule, lib, "sv_disconnect_module")
	purego.RegisterLibFunc(&findModule, lib, "sv_find_module")
	purego.RegisterLibFunc(&getModuleFlags, lib, "sv_get_module_flags")
	purego.RegisterLibFunc(&getModuleName, lib, "sv_get_module_name")
	purego.RegisterLibFunc(&getModuleCtlName, lib, "sv_get_module_ctl_name")
	purego.RegisterLibFunc(&getNumberOfModuleCtls, lib, "sv_get_number_of_module_ctls")
	purego.RegisterLibFunc(&getModuleCtlValue, lib, "sv_get_module_ctl_value")
	purego.RegisterLibFunc(&setModuleCtlValue, lib, "sv_set_module_ctl_value")
	purego.RegisterLibFunc(&getTicks, lib, "sv_get_ticks")
	purego.RegisterLibFunc(&getTicksPerSecond, lib, "sv_get_ticks_per_second")
	purego.RegisterLibFunc(&getModuleFinetuneRelativeNote, lib, "sv_get_module_finetune")
	purego.RegisterLibFunc(&setModuleFinetune, lib, "sv_set_module_finetune")
	purego.RegisterLibFunc(&setModuleRelativeNote, lib, "sv_set_module_relnote")

	extras := ""
	sampleRate := 0
	flags := uint32(0)

	if config != nil {
		extras = config.ExtraString
		sampleRate = config.SampleRate
		flags = config.Flags
	}

	if sampleRate <= 0 {
		sampleRate = 44100
	}

	ver := initEngine(extras, sampleRate, flags)
	if ver < 0 {
		engine.Initialized = false
		return nil, errors.New("error in initializing:" + strconv.Itoa(int(ver)))
	}

	// ver = 67846 // 0x010906 for v1.9.6.

	// major := ver >> 16
	// minor1 := ver &^ (major << 16) >> 8
	// minor2 := ver - (major << 16) - (minor1 << 8)

	major := (ver >> 16) & 255
	minor1 := (ver >> 8) & 255
	minor2 := (ver) & 255

	engine.MajorVersion = int(major)
	engine.MinorVersion = int(minor1)
	engine.MinorVersion2 = int(minor2)

	engine.Initialized = true

	engine.libPath = libraryPath

	return engine, nil

}

// Deinit deinitializes the Sunvox Engine.
// If for whatever reason that cannot be done, Deinit returns an error.
//
// It seems like Deinit() doesn't really work properly at the moment, so it's best not to rely on it.
func (e *Engine) Deinit() error {
	res := deinitEngine()

	if res != 0 {
		return errors.New(fmt.Sprintf("error deinitializing sunvox engine; error code %d", res))
	}

	return nil
}

// Creates a Channel with the provided ID of any type to identify it.
// Note that the Engine can only maintain 16 open channels maximum at a time.
func (e *Engine) NewChannel(id any) (*Channel, error) {

	if !e.Initialized {
		return nil, errors.New("error: engine has not been initialized")
	}

	// Otherwise create a new one

	if e.ChannelCount() >= 16 {
		return nil, errors.New("error: a maximum of 16 channels have been created already; close an existing channel")
	}

	slotID := 0
	for i, s := range e.channels {
		slotID = i
		if s == nil {
			break
		}
	}

	res := openSlot(slotID)

	if res != 0 {
		return nil, errors.New("error: error creating Channel; error code" + strconv.Itoa(int(res)))
	}

	slot := newSlot(id, slotID)
	e.channels[slotID] = slot
	return slot, nil

}

// Returns the total number of open Channels in the Engine.
func (e *Engine) ChannelCount() int {
	num := 0
	for _, s := range e.channels {
		if s == nil {
			continue
		}
		num++
	}
	return num
}

type ChannelFindMode int

const (
	ChannelFindAny        ChannelFindMode = iota // Return any Slot with a matching ID, regardless of if it's playing or not
	ChannelFindPlaying                           // Return any Slot with a matching ID that is currently playing
	ChannelFindNotPlaying                        // Return any Slot with a matching ID that is currently not playing
)

// Returns the first Slot with the given ID.
// playing indicates whether to only focus on Slots that are playing or not (or either).
// optional indicates whether to return the first Slot with the given ID, regardless of its playback status (e.g. if the find mode is optional).
func (e *Engine) ChannelFind(id any, playing ChannelFindMode, optional bool) *Channel {

	var firstFound *Channel

	for i := 0; i < 16; i++ {
		channel := e.channels[i]
		if channel.ID == id {

			if firstFound == nil {
				firstFound = channel
			}

			switch playing {
			case ChannelFindPlaying:
				if channel.IsPlaying() || optional {
					return channel
				}
			case ChannelFindNotPlaying:
				if !channel.IsPlaying() || optional {
					return channel
				}
			// case SlotAny:
			default:
				return channel
			}

		}
	}

	if optional {
		return firstFound
	}

	return nil
}

// ChannelByIndex returns the Slot with the given index, if it exists and has been created already.
func (e *Engine) ChannelByIndex(index int) *Channel {
	return e.channels[index]
}

// ForEachChannel loops through each created Slot in the engine.
func (e *Engine) ForEachChannel(forEach func(slot *Channel) bool) {

	for _, c := range e.channels {
		if !forEach(c) {
			break
		}
	}

}

// IsPlayingFilename returns the Slot that has been loaded a project of the given filename.
func (e *Engine) ChannelByFilepath(filename string) *Channel {
	for _, c := range e.channels {
		if c.Filepath() == filename {
			return c
		}
	}
	return nil
}

// SampleRate returns the sample rate of the engine.
func (e *Engine) SampleRate() (int, error) {
	sampleRate := getSampleRate()
	if sampleRate < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving engine sample rate: %d", sampleRate))
	}
	return int(sampleRate), nil
}

// Ticks returns the system ticks, used for setting the event timestamp.
func (s *Engine) Ticks() uint32 {
	return getTicks()
}

// TicksPerSecond returns the system ticks, used for setting the event timestamp.
func (s *Engine) TicksPerSecond() uint32 {
	return getTicksPerSecond()
}

// Channel represents a project to play back audio in.
// Each Channel can play, seek / rewind, load a .sunvox file, etc.
type Channel struct {
	byteData []byte
	Index    int
	ID       any
	playing  atomic.Bool
	filepath string

	hasCustomLoop   bool
	customLoopStart int
	customLoopEnd   int

	goroutineCancels map[string]chan bool

	mutex     sync.Mutex
	closeSlot chan bool
	actions   chan *Future

	patternCache cache
}

func newSlot(id any, index int) *Channel {
	channel := &Channel{
		ID:               id,
		Index:            index,
		goroutineCancels: map[string]chan bool{},
		closeSlot:        make(chan bool, 1),
		actions:          make(chan *Future, 100),

		patternCache: newCache(),
	}

	go func(c *Channel) {
		for {

			select {
			case <-c.closeSlot:
				return
			default:
				if len(c.actions) > 0 {
					c.mutex.Lock()
					for len(c.actions) > 0 {
						action := <-c.actions
						action.resultChan <- action.function()
					}
					c.mutex.Unlock()
				} else {
					time.Sleep(time.Millisecond * 5)
				}
				// pass
			}

		}
	}(channel)

	return channel

}

func (c *Channel) String() string {
	if c.filepath != "" {
		return "< Sunvox Channel : [ Project : " + c.filepath + " ] >"
	} else if len(c.byteData) > 0 {
		return "< Sunvox Channel : [ Song Data ] > "
	}
	return "< Sunvox Channel : [ Empty Song Data ] >"
}

// LoadFileFromPath simply loads a file from the given filepath.
func (c *Channel) LoadFromFilepath(filepath string) error {
	file, err := os.ReadFile(filepath)
	if err != nil {
		c.byteData = c.byteData[:0]
		return err
	}
	err = c.LoadFromBytes(file)
	c.filepath = filepath
	return err
}

// LoadFile loads a slice of bytes obtained from reading a .sunvox file.
//
// All loading functions will fail if a Slot has already begun to play back audio from a Sunvox Project.
// If you want to load a different file, close the channel and reopen it.
func (c *Channel) LoadFromBytes(data []byte) error {

	loaded := loadFileFromMemory(c.Index, data, uint32(len(data)))
	if loaded != 0 {
		c.byteData = c.byteData[:0]
		return errors.New(fmt.Sprintf("error loading sunvox project data: %d", loaded))
	}
	c.byteData = data
	c.filepath = ""

	// Clear the cache
	c.patternCache.Clear()

	// Cache stuff
	c.ForEachPattern(func(pattern *Pattern) bool {
		pattern.LineCount()
		pattern.CloneParent()
		return true
	})

	return nil
}

// LoadFileFromFS loads a file of the provided filename from the given file system.
func (c *Channel) LoadFromFS(fileSys fs.FS, filename string) error {
	data, err := fs.ReadFile(fileSys, filename)
	if err != nil {
		c.byteData = c.byteData[:0]
		return err
	}
	err = c.LoadFromBytes(data)
	c.filepath = filename
	return err
}

// Filepath returns the filepath if a .sunvox file was loaded through LoadFromFS or LoadFromFilepath function.
// If it was loaded through LoadFileFromBytes(), this function will just return an empty string.
func (c *Channel) Filepath() string {
	return c.filepath
}

// SetFilepath sets the filepath of the Channel.
func (c *Channel) SetFilepath(fname string) {
	c.filepath = fname
}

// IsValid returns if the Slot has data loaded.
func (c *Channel) IsValid() bool {
	return len(c.byteData) > 0
}

// SongName returns the name for the project loaded in the channel.
// If there is an issue getting the song name, the function will just return an empty string.
func (c *Channel) SongName() string {
	return getSongName(c.Index)
}

// SetSongName sets the name for the project loaded in the channel.
// If there is an issue getting the song name, the function will return an error.
func (c *Channel) SetSongName(name string) error {
	res := setSongName(c.Index, name)

	if res != 0 {
		return errors.New(fmt.Sprintf("error setting the project name for the project loaded in channel index %d; error code %d", c.Index, res))
	}

	return nil

}

// SetVolume sets the volume of the project loaded in the channel. Valid values range from 0 to 1. The fidelity is in 1/256 steps.
func (c *Channel) SetVolume(volume float32) {
	if volume > 1 {
		volume = 1
	}
	if volume < 0 {
		volume = 0
	}
	setSlotVolume(c.Index, int(volume*256))
}

// Volume returns the current volume of the Channel, ranging from 0 to 1.
func (c *Channel) Volume() (float32, error) {
	res := setSlotVolume(c.Index, -1) // Negative values are ignored; the function returns the current volume

	if res < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving Channel index %d volume; error code %d", c.Index, res))
	}

	return float32(res) / 256, nil

}

// Plays the song contained within the Channel from the beginning (line number 0).
// If the Channel is unable to execute the function for whatever reason, the Future will contain an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) PlayFromBeginning() *Future {

	c.playing.Store(true)

	future := newFuture(func() any {

		if !c.IsValid() {
			return errors.New(fmt.Sprintf("Channel not loaded"))
		}

		// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
		c.PauseAudioEngine()
		defer c.ResumeAudioEngine()

		res := playFromBeginning(c.Index)
		if res < 0 {
			c.playing.Store(false)
			return errors.New(fmt.Sprintf("error playing Channel index %d; error code %d", c.Index, res))
		}

		return nil

	})

	c.actions <- future

	return future

}

// Play plays the song contained within the Channel from wherever the playhead currently is.
// It will also resume playback on stopped Channels.
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Play() *Future {

	c.playing.Store(true)

	future := newFuture(func() any {

		if !c.IsValid() {
			return errors.New(fmt.Sprintf("Channel not loaded"))
		}

		// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
		c.PauseAudioEngine()
		defer c.ResumeAudioEngine()

		res := play(c.Index)
		if res < 0 {
			c.playing.Store(false)
			return errors.New(fmt.Sprintf("error playing Channel index %d; error code %d", c.Index, res))
		}

		return nil

	})

	c.actions <- future

	return future
}

// Seek seeks playback to the given line number.
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Seek(lineNum int) *Future {

	future := newFuture(func() any {

		if !c.IsValid() {
			return errors.New(fmt.Sprintf("Channel not loaded"))
		}

		// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
		c.PauseAudioEngine()
		defer c.ResumeAudioEngine()

		res := rewind(c.Index, lineNum)

		if res != 0 {
			return errors.New(fmt.Sprintf("error seeking Channel index %d; error code %d", c.Index, res))
		}

		return nil

	})

	return future

}

// Stop stops / pauses audio playback that is currently playing back through the Channel.
// If executed the second time, all continuing audio (like repeating echos or delays) is stopped, like in Sunvox.
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
//
// The function returns a Future.
func (c *Channel) Stop() *Future {

	c.playing.Store(false)

	future := newFuture(func() any {

		if !c.IsValid() {
			return errors.New(fmt.Sprintf("Channel not loaded"))
		}

		// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
		c.PauseAudioEngine()
		defer c.ResumeAudioEngine()

		res := stop(c.Index)

		if res != 0 {
			return errors.New(fmt.Sprintf("error seeking Channel index %d; error code %d", c.Index, res))
		}

		return nil

	})

	c.actions <- future

	return future

}

const customLoopLineAmount = 99999999

// SetCustomLoop loops a stretch of patterns between two line numbers by isolating them.
// This is done by moving all other patterns to the left, to "before" line 0, and moving the
// remaining patterns between the ranges specified to start at line 0.
// This way, normal playback goes from line 0 to the end of the pattern range specified.
//
// Be sure to restart playback from the beginning / line 0 after calling SetCustomLoop, as Sunvox's engine
// finds the bounds of the current song for looping / ending purposes when playback is initiated.
func (c *Channel) SetCustomLoop(startX, endX int) {

	if startX == c.customLoopStart && endX == c.customLoopEnd {
		return
	}

	c.ResetCustomLoop()

	// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
	c.PauseAudioEngine()
	defer c.ResumeAudioEngine()

	leastX := math.MaxInt

	c.ForEachPattern(func(pattern *Pattern) bool {

		lc, err := pattern.LineCount()
		if err != nil {
			return true
		}

		if pattern.CustomLooplessX() >= startX && pattern.CustomLooplessX()+lc <= endX {
			if pattern.CustomLooplessX() < leastX {
				leastX = pattern.CustomLooplessX()
			}
		} else if pattern.X() > -100_000 {
			pattern.Move(-customLoopLineAmount, 0)
		}
		return true

	})

	c.ForEachPattern(func(pattern *Pattern) bool {
		if pattern.X() > 0 {
			pattern.Move(-leastX, 0)
		}
		return true
	})

	c.hasCustomLoop = true
	c.customLoopStart = leastX
	c.customLoopEnd = endX - leastX

}

// CustomLoopStart returns the start of the custom loop, if one is set.
// If one is not set, then it returns -1.
func (c *Channel) CustomLoopStart() int {
	if c.hasCustomLoop {
		return c.customLoopStart
	}
	return 0
}

// CustomLoopEnd returns the end of the custom loop, if one is set.
// If one is not set, then it returns -1.
func (c *Channel) CustomLoopEnd() int {
	if c.hasCustomLoop {
		return c.customLoopEnd
	}
	return 0
}

// ResetCustomLoop resets any custom loop by moving Patterns back to their original locations.
func (c *Channel) ResetCustomLoop() {

	if !c.hasCustomLoop {
		return
	}

	// It's faster to make changes while the audio engine is paused, regardless of if a song is playing.
	c.PauseAudioEngine()
	defer c.ResumeAudioEngine()

	c.ForEachPattern(func(pattern *Pattern) bool {

		if pattern.X() < 0 {
			pattern.Move(customLoopLineAmount, 0)
		} else {
			pattern.Move(c.customLoopStart, 0)
		}

		return true
	})

	c.customLoopStart = 0
	c.customLoopEnd = 0
	c.hasCustomLoop = false

}

// HasCustomLoop returns if a custom loop is set.
func (c *Channel) HasCustomLoop() bool {
	return c.hasCustomLoop
}

// SetOnCurrentLineChange sets a callback to be run on another goroutine that signals when the line changes.
// (Note that Sunvox's audio engine is going to be ahead of the callback by some time.
// Also note that when playing a song from beginning, the playhead goes to -1 momentarily.)
//
// pollResolution is the resolution of the polling for the callback / amount of time slept between polls.
// If less than or equal to 0, it will be the default (10ms / 100 times per second).
// onLineChange is the callback to be called; if it returns false, the goroutine exits.
//
// The goroutine will exit if the Channel closes or another callback is set.
// Setting onLineChange to nil will cancel any currently running callback.
func (c *Channel) SetOnCurrentLineChange(pollResolution time.Duration, onLinechange func(line int) bool) {

	// Attempt to cancel a running goroutine if one has been set for this callback
	c.cancelRunningGoroutine("SetOnCurrentLineChange")

	if onLinechange == nil {
		return
	}

	if pollResolution <= 0 {
		pollResolution = time.Millisecond * 10
	}

	cancel := make(chan bool, 1)

	go func(cancel chan bool) {
		line := -999999999
		for {

			select {
			case <-cancel:
				return
			default:

				l := c.CurrentLine()

				if l != line {
					if !onLinechange(l) {
						return
					}
					line = l
				}
			}

			time.Sleep(pollResolution)

		}
	}(cancel)
	c.goroutineCancels["SetOnCurrentLineChange"] = cancel
}

// SetOnPatternTouch sets a callback to be run on another goroutine when patterns are touched by the playhead during playback.
// (Note that Sunvox's audio engine is going to be ahead of the callback by some time.
// Also note that when playing a song from beginning, the playhead goes to -1 momentarily,
// so there will be a false execution of the callback on first run.)
//
// pollResolution is the resolution of the polling for the callback / amount of time slept between polls.
// If less than or equal to 0, it will be the default (10ms / 100 times per second).
// onPatternTouch is the callback to be called with the Pattern that was touched. The callback must return a boolean value;
// if it returns false, the goroutine exits.
// justStarted indicates if the pattern is just starting to be played. If false, the pattern is just finishing being played.
//
// The goroutine will exit if the Channel closes or another callback is set.
// Setting onPatternTouch to nil will cancel any currently running callback.
func (c *Channel) SetOnPatternTouch(pollResolution time.Duration, onPatternTouch func(p *Pattern, justStarted bool) bool) {

	// Attempt to cancel a running goroutine if one has been set for this callback
	c.cancelRunningGoroutine("SetOnPatternTouch")

	if onPatternTouch == nil {
		return
	}

	if pollResolution <= 0 {
		pollResolution = time.Millisecond * 10
	}

	cancel := make(chan bool, 1)

	go func(cancel chan bool) {

		touchingPatterns := map[int]struct{}{}
		wasTouchingPatterns := map[int]struct{}{}

		for {

			select {
			case <-cancel:
				return
			default:

				l := c.CurrentLine()
				c.ForEachPattern(func(pattern *Pattern) bool {
					lc, _ := pattern.LineCount()

					if l >= pattern.X() && l <= pattern.X()+lc {
						touchingPatterns[pattern.Index] = struct{}{}
					}
					return true
				})

				for patternIndex := range touchingPatterns {
					_, wasTouching := wasTouchingPatterns[patternIndex]
					if !wasTouching {
						if !onPatternTouch(c.PatternByIndex(patternIndex), true) {
							return
						}
					}
				}

				for patternIndex := range wasTouchingPatterns {
					_, nowTouching := touchingPatterns[patternIndex]
					if !nowTouching {
						if !onPatternTouch(c.PatternByIndex(patternIndex), false) {
							return
						}
					}
				}

				clear(wasTouchingPatterns)

				for k, v := range touchingPatterns {
					wasTouchingPatterns[k] = v
				}

				clear(touchingPatterns)

			}

			time.Sleep(pollResolution)

		}

	}(cancel)

	c.goroutineCancels["SetOnPatternTouch"] = cancel

}

// CurrentSignalLevel returns the current signal level of the engine, ranging from 0 to 1 for the left
// and right audio channels.
func (c *Channel) CurrentSignalLevel() (float32, float32) {
	left := getCurrentSignalLevel(c.Index, 0)
	right := getCurrentSignalLevel(c.Index, 1)
	return float32(left) / 255, float32(right) / 255
}

// CurrentLine returns the current line of playback for the Sunvox project playing through the Channel.
func (c *Channel) CurrentLine() int {
	return int(getCurrentLine(c.Index))
}

// LengthInFrames returns the length of the project in frames.
func (c *Channel) LengthInFrames() int {
	return int(getLengthFrames(c.Index))
}

// LengthInFrames returns the length of the project in frames.
func (c *Channel) LengthInLines() int {
	return int(getLengthLines(c.Index))
}

// Length returns the length of the project as a time.Duration.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Length() (time.Duration, error) {
	sampleRate, err := engine.SampleRate()
	if err != nil {
		return 0, errors.New("error calculating the length of the sunvox project in time due to a sample rate retrieval issue")
	}
	l := float32(c.LengthInFrames()) / float32(sampleRate)
	return time.Duration(l) * time.Second, nil
}

// PauseAudioEngine pauses the global audio playback engine in Sunvox for the project in this Channel.
// When paused, all audio stops (including echos, delays, etc).
//
// This does not pause the playback state of the project
// (i.e. if it was playing a song, it still is, even if the audio engine is paused, regardless of if a song is playing.).
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) PauseAudioEngine() error {
	res := pause(c.Index)
	if res < 0 {
		return errors.New(fmt.Sprintf("error playing Channel index %d; error code %d", c.Index, res))
	}
	return nil
}

// ResumeAudioEngine resumes the global audio playback engine in Sunvox for the project in this Channel.
// When resumed, any executing audio continues (including echos, delays, etc).
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) ResumeAudioEngine() error {
	res := resume(c.Index)
	if res < 0 {
		return errors.New(fmt.Sprintf("error playing Channel index %d; error code %d", c.Index, res))
	}
	return nil
}

// IsLooping returns if the Channel is set to loop audio playback (which is the default).
func (c *Channel) IsLooping() bool {
	return getAutostop(c.Index) == 0
}

// SetLooping sets whether the Channel should loop.
//
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) SetLooping(loop bool) error {

	if loop == c.IsLooping() {
		return nil
	}

	c.PauseAudioEngine()
	defer c.ResumeAudioEngine()

	st := 1
	if loop {
		st = 0
	}

	res := setAutostop(c.Index, st)

	if res != 0 {
		return errors.New(fmt.Sprintf("error setting loop on Channel index %d; error code %d", c.Index, res))
	}

	return nil
}

// Returns if the channel is currently playing back audio.
// This will return true even if a one-shot / non-looped song is stopped at the end of the song.
func (c *Channel) IsPlaying() bool {
	return c.playing.Load()
}

// Returns if the channel is at the end of the song (only if the song does not loop).
func (c *Channel) IsAtEndOfSong() bool {
	return endOfSong(c.Index) == 1
}

// PatternCount returns the number of patterns in the channel, and an error if it was impossible to determine.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) PatternCount() (int, error) {

	// number of pattern slots, not number of patterns
	slotCount := getNumberOfPatternSlots(c.Index)

	if slotCount < 0 {
		return 0, errors.New(fmt.Sprintf("error getting pattern count for Channel index %d; error code %d", c.Index, slotCount))
	}

	patternCount := 0

	for i := range slotCount {
		if getPatternLineCount(c.Index, int(i)) > 0 {
			patternCount++
		}
	}

	return patternCount, nil

}

// PatternByName returns a Pattern with the specified name; if it doesn't exist, PatternByName will return nil.
func (c *Channel) PatternByName(name string) *Pattern {
	patternID := findPattern(c.Index, name)
	if patternID >= 0 {
		return &Pattern{Channel: c, Index: int(patternID)}
	}
	return nil
}

// PatternByIndex returnss the specified numeric patternIndex argument.
// If patternIndex is outside of the range of patterns in the song, PatternByIndex will return nil.
func (c *Channel) PatternByIndex(patternIndex int) *Pattern {

	patternCount, err := c.PatternCount()
	if err != nil {
		return nil
	}

	if patternIndex < 0 || patternIndex > patternCount {
		return nil
	}

	if getPatternLineCount(c.Index, patternIndex) <= 0 {
		return nil
	}

	return &Pattern{
		Channel: c,
		Index:   patternIndex,
	}

}

// ForEachPattern iterates through all patterns contained in the Channel and executes the provided forEach
// function on each one. If the function returns false, the function stops iterating through the pattern set.
func (c *Channel) ForEachPattern(forEach func(pattern *Pattern) bool) {
	count, err := c.PatternCount()
	if err != nil {
		return
	}
	for i := 0; i < count; i++ {
		p := &Pattern{
			Channel: c,
			Index:   i,
		}
		if !forEach(p) {
			break
		}
	}
}

// Locks the channel for simultaneous read/write from different threads / goroutines for the same channel.
// Some functions marked as "USE LOCK/UNLOCK" can't work without locking at all.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Lock() error {
	res := lock(c.Index)
	if res != 0 {
		return errors.New(fmt.Sprintf("error locking channel %d", c.Index))
	}
	return nil
}

// Unlocks the channel for simultaneous read/write from different threads / goroutines for the same channel.
// Some functions marked as "USE LOCK/UNLOCK" can't work without locking at all.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Unlock() error {
	res := unlock(c.Index)
	if res != 0 {
		return errors.New(fmt.Sprintf("error unlocking channel %d", c.Index))
	}
	return nil
}

// Close closes the channel and removes it from playback.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) Close() error {
	res := closeSlot(c.Index)
	if res != 0 {
		return errors.New(fmt.Sprintf("error closing channel %d", c.Index))
	}

	slices.Replace(engine.channels, c.Index, c.Index+1, nil)

	// delete(engine.slots, s.Index)

	// Cancel all running callback goroutines
	c.cancelRunningGoroutine("")
	c.closeSlot <- true

	return nil
}

func (c *Channel) cancelRunningGoroutine(cancelName string) {
	if cancelName == "" {
		for _, c := range c.goroutineCancels {
			c <- true
		}
		clear(c.goroutineCancels)
	} else {
		if c, ok := c.goroutineCancels[cancelName]; ok {
			c <- true
		}
		delete(c.goroutineCancels, cancelName)
	}
}

// SetEventTimestamps sets the timestamp for sending events. The final timestamps is when the event
// can be heard from the speakers. If setTimestamp is false, then the event will be automatically set to
// the current time. Otherwise, the resulting time is the timestamp + sound latency * 2 (with timestamp
// being retrieved from GetTicks()).
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) SetEventTimestamp(setTimestamp bool, timestamp uint32) error {
	set := 0
	if setTimestamp {
		set = 1
	}
	res := setEventT(c.Index, set, timestamp)
	if res < 0 {
		return errors.New(fmt.Sprintf("error sending event to channel %d", c.Index))
	}
	return nil
}

func (c *Channel) SendEvent(trackNum, note, velocity, module, ctrlEffect, parameterValue int) error {
	res := sendEvent(c.Index, trackNum, note, velocity, module, ctrlEffect, parameterValue)
	if res < 0 {
		return errors.New(fmt.Sprintf("error sending event to channel %d", c.Index))
	}
	return nil
}

// Pattern represents a pattern in a Sunvox song.
type Pattern struct {
	Channel *Channel
	Index   int
}

// IsValid returns if the pattern exists (specifically, if the pattern has any lines).
func (p *Pattern) IsValid() bool {
	lc, err := p.LineCount()
	return err == nil && lc > 0
}

// IsTouchingPlayhead returns if the channel is currently touching the playhead.
func (p *Pattern) IsTouchingPlayhead() bool {
	line := p.Channel.CurrentLine()
	return p.IsValid() && line >= p.X() && line <= p.X2()
}

// IsClone returns if the Pattern is a clone or not.
func (p *Pattern) IsClone() bool {
	return p.CloneParent() != nil
}

// If the Pattern is a clone, CloneParent returns the Pattern that it is a clone of.
// If the Pattern is not a clone, the function returns nil.
func (p *Pattern) CloneParent() *Pattern {

	if clone := p.Channel.patternCache.Get(p.Index, "CloneParent"); clone != nil {
		return clone.(*Pattern)
	}

	// The idea behind this is that we change the name of the pattern to be some random string;
	// We then call Channel.PatternByName() with the changed name.
	// The first pattern returned with that name has to be a non-cloned pattern because it
	// wouldn't make sense for a clone to have a lower pattern number than the original.
	//
	// If the index returned differs from this pattern's index, then this pattern
	// is a clone of that one. If it's the same, then this is the original pattern, not the clone.

	origName := p.Name()
	defer p.SetName(origName)

	rs := randomString(16)
	p.SetName(rs)
	orig := p.Channel.PatternByName(rs)

	if orig != nil && orig.Index != p.Index {
		p.Channel.patternCache.Set(p.Index, "CloneParent", orig)
		return orig
	}

	p.Channel.patternCache.Set(p.Index, "CloneParent", nil)
	return nil
}

// SetXY sets the X (line position) and Y of the pattern to the given values.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) SetXY(x, y int) error {
	p.Channel.PauseAudioEngine()
	defer p.Channel.ResumeAudioEngine()

	p.Channel.mutex.Lock()
	defer p.Channel.mutex.Unlock()

	p.Channel.Lock()
	res := setPatternXY(p.Channel.Index, p.Index, x, y)
	if res != 0 {
		return errors.New(fmt.Sprintf("error setting pattern %d x, y to %d, %d in channel %d; error code %d", p.Index, x, y, p.Channel.Index, res))
	}
	p.Channel.Unlock()
	return nil
}

// Move moves the pattern by the dx (with dx being in lines) and dy values specified.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) Move(dx, dy int) error {
	x := p.X()
	y := p.Y()
	return p.SetXY(x+dx, y+dy)
}

// X returns the Line number (x-coordinate) of the pattern.
func (p *Pattern) X() int {
	return int(getPatternX(p.Channel.Index, p.Index))
}

// Y returns the Y coordinate of the pattern.
func (p *Pattern) Y() int {
	return int(getPatternY(p.Channel.Index, p.Index))
}

// Returns the ending line number (x-coordinate) of the pattern.
func (p *Pattern) X2() int {
	lc, _ := p.LineCount()
	return p.X() + lc
}

// CustomLooplessX returns the Line number (x-coordinate) of the pattern as if there was no
// custom loop set.
func (p *Pattern) CustomLooplessX() int {
	x := p.X()
	if p.Channel.hasCustomLoop {
		// Less than -100K line number, we're gonna assume it must be due to a custom loop, haha
		if x < -100_000 {
			x += customLoopLineAmount
		} else {
			x += p.Channel.customLoopStart
		}
	}
	return x
}

// CustomLooplessX2 returns the Line number (x-coordinate) of the end of the pattern in Sunvox as if there was no
// custom loop set.
func (p *Pattern) CustomLooplessX2() int {
	x := p.X2()
	if p.Channel.hasCustomLoop {
		// Less than -100K line number, we're gonna assume it must be due to a custom loop, haha
		if x < -100_000 {
			x += customLoopLineAmount
		} else {
			x += p.Channel.customLoopStart
		}
	}
	return x
}

// Name returns the name of the given Pattern.
func (p *Pattern) Name() string {
	return getPatternName(p.Channel.Index, p.Index)
}

// SetName sets the name of the given Pattern to the specified string.
func (p *Pattern) SetName(name string) error {
	if err := p.Channel.Lock(); err != nil {
		return err
	}

	err := setPatternName(p.Channel.Index, p.Index, name)
	if err < 0 {
		return errors.New(fmt.Sprintf("error setting pattern %d name to %s in channel %d; error code %d", p.Index, name, p.Channel.Index, err))
	}

	if err := p.Channel.Unlock(); err != nil {
		return err
	}

	return nil

}

// SetMute sets the pattern to be muted (or not). It returns whether the channel was previously muted or not,
// and an error if muting could not be done for whatever reason.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) SetMute(muted bool) (bool, error) {
	m := 0
	if muted {
		m = 1
	}

	if err := p.Channel.Lock(); err != nil {
		return false, err
	}

	res := setPatternMute(int32(p.Channel.Index), int32(p.Index), int32(m))

	if err := p.Channel.Unlock(); err != nil {
		return false, err
	}

	if res < 0 {
		return false, errors.New(fmt.Sprintf("error muting pattern %d in channel %d; error code %d", p.Index, p.Channel.Index, res))
	}

	if res == 1 {
		return true, nil
	}
	return false, nil
}

var cachedPatternData = map[int]map[string]any{}

// LineCount returns the number of lines in the pattern.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) LineCount() (int, error) {

	if v := p.Channel.patternCache.Get(p.Index, "LineCount"); v != nil {
		return v.(int), nil
	}

	p.Channel.PauseAudioEngine()
	defer p.Channel.ResumeAudioEngine()

	res := getPatternLineCount(p.Channel.Index, p.Index)
	if res < 0 {
		return int(res), errors.New(fmt.Sprintf("error getting pattern line count from channel %d and pattern %d", p.Channel.Index, p.Index))
	}

	p.Channel.patternCache.Set(p.Index, "LineCount", int(res))

	return int(res), nil
}

// TrackCount returns the number of tracks in the pattern.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) TrackCount() (int, error) {

	res := getPatternTrackCount(p.Channel.Index, p.Index)
	if res < 0 {
		return int(res), errors.New(fmt.Sprintf("error getting pattern track count from channel %d and pattern %d", p.Channel.Index, p.Index))
	}
	return int(res), nil
}

// Data returns the data from the pattern for reading and modification.
// If the Pattern is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (p *Pattern) Data() (*PatternData, error) {

	p.Channel.mutex.Lock()
	defer p.Channel.mutex.Unlock()

	p.Channel.Lock()
	defer p.Channel.Unlock()

	addr := getPatternData(p.Channel.Index, p.Index)

	lineCount, err := p.LineCount()
	if err != nil {
		return nil, err
	}

	trackCount, err := p.TrackCount()
	if err != nil {
		return nil, err
	}

	res := &PatternData{
		trackCount: trackCount,
		Data:       (unsafe.Slice(addr, lineCount*trackCount)),
	}

	return res, nil
}

// ModuleByName returns the module by the specified moduleName.
// If a module with the specified name cannot be found, the function returns nil.
func (c *Channel) ModuleByName(moduleName string) *Module {
	id := findModule(c.Index, moduleName)
	if id < 0 {
		return nil
	}
	return &Module{
		Channel: c,
		Index:   int(id),
	}
}

// ForEachModule iterates through all modules in the project to execute a given function (forEach()) for
// each module. If the function returns false, the function will stop iteration.
func (c *Channel) ForEachModule(forEach func(module *Module) bool) error {
	modCount := 0
	maxModCount, err := c.ModuleCount()
	if err != nil {
		return err
	}
	for i := 0; i < maxModCount; i++ {
		mod := c.ModuleByIndex(i)
		if mod == nil {
			continue
		}
		if !forEach(mod) {
			break
		}
		modCount++
	}
	return nil
}

// ModuleCount returns the number of modules in the project.
// If the Channel is unable to execute the function for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) ModuleCount() (int, error) {

	// number of module slots, not number of modules, as modules take up slots when created and deleted
	slotCount := getNumberOfModuleSlots(c.Index)

	if slotCount < 0 {
		return 0, errors.New(fmt.Sprintf("error getting module count for Channel index %d; error code %d", c.Index, slotCount))
	}

	moduleCount := 0

	for i := 0; i < int(slotCount); i++ {
		if flags := getModuleFlags(c.Index, i); flags >= 0 && (flags&ModuleFlagExists > 0) {
			moduleCount++
		}
	}

	return moduleCount, nil

}

// ModuleByIndex returns a module by the given index - this can be hexadecimal (e.g. 0x1a) to match
// the module's index in Sunvox.
func (c *Channel) ModuleByIndex(moduleIndex int) *Module {

	if moduleIndex < 0 {
		return nil
	}

	if flags := getModuleFlags(c.Index, moduleIndex); flags >= 0 && (flags&ModuleFlagExists > 0) {
		return &Module{
			Channel: c,
			Index:   moduleIndex,
		}
	}

	return nil
}

// OutputModule returns the output module for the Channel.
func (c *Channel) OutputModule() *Module {
	return &Module{
		Channel: c,
		Index:   0, // Output is index 0
	}
}

// SetBPM sets the BPM for playback in the channel to the desired BPM (cast down to integers), with a minimum of 32 BPM.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) SetBPM(bpm float32) error {
	if bpm < 0x0020 {
		bpm = 0x0020
	}
	return c.SendEvent(0, 0, 0, 0, 0x000f, int(bpm))
}

// BPM returns the beats per minute for the song in the channel as a float32 for easy speed multiplication.
func (c *Channel) BPM() float32 {
	return float32(getSongBPM(c.Index))
}

// SetTPL sets the TPL (ticks per line) for the project. The maximum value is 1F (31).
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (c *Channel) SetTPL(tpl int) error {
	if tpl > 0x001F {
		tpl = 0x001F
	}
	return c.SendEvent(0, 0, 0, 0, 0x000f, tpl)
}

// TPL returns the ticks per line for the song in the channel.
func (c *Channel) TPL() int {
	return int(getSongTPL(c.Index))
}

// TPM returns the number of ticks per minute of the project in the channel.
func (c *Channel) TPM() float32 {
	// In Sunvox, 1 beat = 24 ticks
	return c.BPM() * 24
}

// LPM returns the number of lines per minute of the project in the channel.
func (c *Channel) LPM() float32 {
	// In Sunvox, 1 beat = 24 ticks
	return c.TPM() / float32(c.TPL())
}

// Module represents a module connected to other modules in a Sunvox project.
type Module struct {
	Channel *Channel
	Index   int
}

// Name is the name of the module in the project.
func (m *Module) Name() string {
	return getModuleName(m.Channel.Index, m.Index)
}

// IsValid returns if the Module is valid / exists.
func (m *Module) IsValid() bool {
	flags := getModuleFlags(m.Channel.Index, m.Index)
	return flags >= 0 && (flags&ModuleFlagExists > 0)
}

// Flags returns the flags set on the given module as a int32 flag set.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) Flags() (int32, error) {
	flags := getModuleFlags(m.Channel.Index, m.Index)
	if flags < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving flags for module %d of name %s in channel %d; error code %d", m.Index, m.Name(), m.Channel.Index))
	}
	return flags, nil
}

// Sets the bypass, solo, and mute values for the module. Note that this works only for instruments, not effects.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) SetBSM(bypass, solo, mute bool) error {
	bsm := 0
	if bypass {
		bsm += 256
	}
	if solo {
		bsm += 16
	}
	if mute {
		bsm += 1
	}
	return m.Channel.SendEvent(0, 0, 0, m.Index, 0x0013, bsm)
}

// ControllerValue returns the value associated with the control index - for hexadecimal, you can precede the value with "0x".
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) ControllerValue(ctrlNum int) (int, error) {
	if ctrlNum <= 0 {
		return 0, errors.New(fmt.Sprintf("error getting controller value; controllers 0 and below don't exist"))
	}
	if res := getModuleCtlValue(m.Channel.Index, m.Index, ctrlNum-1, 2); res < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving controller %d value; error code %d", ctrlNum, res))
	} else {
		return int(res), nil
	}
}

// ControllerName returns the name associated with the control index - for hexadecimal, you can precede the value with "0x".
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) ControllerName(ctrlNum int) (string, error) {
	if ctrlNum <= 0 {
		return "", errors.New(fmt.Sprintf("error getting controller name; controllers 0 and below don't exist"))
	}
	return getModuleCtlName(m.Channel.Index, m.Index, ctrlNum-1), nil
}

// ControllerMinimum returns the minimum value in the range associated with the control index -
// for hexadecimal, you can precede the value with "0x".
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) ControllerMinimum(ctrlNum int) (int, error) {
	if ctrlNum <= 0 {
		return 0, errors.New(fmt.Sprintf("error getting controller minimum value; controllers 0 and below don't exist"))
	}
	if res := getModuleCtlMin(m.Channel.Index, m.Index, ctrlNum-1, 2); res < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving controller %d minimum value; error code %d", ctrlNum, res))
	} else {
		return int(res), nil
	}
}

// ControllerMaximum returns the maximum value in the range associated with the control index -
// for hexadecimal, you can precede the value with "0x".
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) ControllerMaximum(ctrlNum int) (int, error) {
	if ctrlNum <= 0 {
		return 0, errors.New(fmt.Sprintf("error getting controller maximum value; controllers 0 and below don't exist"))
	}
	if res := getModuleCtlMin(m.Channel.Index, m.Index, ctrlNum-1, 2); res < 0 {
		return 0, errors.New(fmt.Sprintf("error retrieving controller %d maximum value; error code %d", ctrlNum, res))
	} else {
		return int(res), nil
	}
}

// SetControlValue sets the numbered controller of ctrlNum to the value indicated.
// ctrlNum is the number of the controller as seen in Sunvox, not the indexed value (i.e. the first controller
// is 1 in Sunvox, so you would use 1 here, 1C in Sunvox is 0x1C here, etc).
// If ctrlNum is less than or equal to zero, SetControlValue returns an error.
// The value should be the logical value from Sunvox for the controller specified, not 0 - 8000.
// Controller #3 for an Analog Generator, panning, ranges from -128 to 128; to set this to 50% right would be:
// channel.ModuleByName("Analog generator").SetControlValue(3, 64)
func (m *Module) SetControllerValue(ctrlNum, value int) error {
	if ctrlNum <= 0 {
		return errors.New(fmt.Sprintf("error setting control; controllers 0 and below don't exist"))
	}
	if res := setModuleCtlValue(m.Channel.Index, m.Index, ctrlNum-1, value, 2); res < 0 {
		return errors.New(fmt.Sprintf("error setting controller %d to value %d; error code %d", ctrlNum, value, res))
	}
	return nil
}

// Connect connects a Module to a specified other Module.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) Connect(dest *Module) error {

	if dest == nil {
		return errors.New(fmt.Sprintf("error connecting module %d (source) to destination module; it is nil", m.Index))
	}

	if err := m.Channel.Lock(); err != nil {
		return err
	}

	if res := connectModule(m.Channel.Index, m.Index, dest.Index); res < 0 {
		return errors.New(fmt.Sprintf("error connecting module %d (source) to module %d (dest); error code %d", m.Index, dest.Index, res))
	}

	if err := m.Channel.Unlock(); err != nil {
		return err
	}

	return nil
}

// Disconnect disconnects a Module from a specified other Module.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) Disconnect(dest *Module) error {

	if dest == nil {
		return errors.New(fmt.Sprintf("error disconnecting module %d (source) from destination module; it is nil", m.Index))
	}

	if err := m.Channel.Lock(); err != nil {
		return err
	}

	if res := disconnectModule(m.Channel.Index, m.Index, dest.Index); res < 0 {
		return errors.New(fmt.Sprintf("error disconnecting module %d (source) to module %d (dest); error code %d", m.Index, dest.Index, res))
	}

	if err := m.Channel.Unlock(); err != nil {
		return err
	}

	return nil
}

// Finetune returns the finetune value of the Module.
func (m *Module) Finetune() uint32 {
	f := getModuleFinetuneRelativeNote(m.Channel.Index, m.Index)
	finetune := f >> 16 & 0xFFFF
	if finetune&0x8000 > 0 {
		finetune -= 0x10000
	}
	return finetune
}

// RelativeNote returns the relative note value for the module.
func (m *Module) RelativeNote() uint32 {
	f := getModuleFinetuneRelativeNote(m.Channel.Index, m.Index)
	relnote := f & 0xFFFF
	if relnote&0x8000 > 0 {
		relnote -= 0x10000
	}
	return relnote
}

// SetFinetune sets the finetune value for the module (with the default being 0).
// The value can range from -256 to 256.
// If the function is unable to execute for whatever reason, it will return an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) SetFinetune(finetune int) error {
	err := setModuleFinetune(m.Channel.Index, m.Index, finetune)
	if err > 0 {
		return errors.New(fmt.Sprintf("error setting finetune for module %d value %d; error code %d", m.Index, finetune, err))
	}
	return nil
}

// SetRelativeNote sets the relative note value for the module (with the default being 0).
// If the function is unable to execute for whatever reason, it will return an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (m *Module) SetRelativeNote(relativeNote int) error {
	err := setModuleRelativeNote(m.Channel.Index, m.Index, relativeNote)
	if err > 0 {
		return errors.New(fmt.Sprintf("error setting finetune for module %d value %d; error code %d", m.Index, relativeNote, err))
	}
	return nil
}

// PatternNoteData represents note data for one line for one track in a pattern's note data.
type PatternNoteData struct {
	Note            uint8
	Velocity        uint8
	Module          uint16
	Controller      uint16
	ControllerValue uint16
}

// PatternData represents note data for all lines for all tracks in a pattern's note data.
type PatternData struct {
	trackCount int
	Data       []PatternNoteData
}

// LineCount returns the number of lines in the pattern data.
func (s PatternData) LineCount() int {
	return len(s.Data) / s.trackCount
}

// TrackCount returns the number of tracks in the pattern data.
func (s PatternData) TrackCount() int {
	return s.trackCount
}

func (s PatternData) noteData(trackNum, lineNum int) (*PatternNoteData, error) {
	i := trackNum + (lineNum * s.trackCount)
	if i < 0 || i > len(s.Data) {
		return nil, errors.New("track number %d or line number %d outside of the range of the pattern")
	}
	return &s.Data[i], nil
}

// Note returns the note of the track and line given, from hexadecimal.
// C5 is 61.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) Note(trackNum, lineNum int) (uint8, error) {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return 0, err
	}
	return note.Note, nil
}

// SetNote sets the note for the given note data to the value specified.
// You can use the NoteCommand constants for special note types.
// C5 is 61.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) SetNote(trackNum, lineNum int, noteValue uint8) error {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return err
	}
	note.Note = noteValue
	return nil
}

// Velocity returns the velocity of the given note data, ranging from 0-129 (with 0 being the default volume level).
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) Velocity(trackNum, lineNum int) (uint8, error) {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return 0, err
	}
	return note.Velocity, nil
}

// SetVelocity sets the velocity of the given note data, ranging from 0-129 (with 0 being the default volume level).
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) SetVelocity(trackNum, lineNum int, velocity uint8) error {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return err
	}
	note.Velocity = velocity
	return nil
}

// Module returns the module number of the given note data for the track and line provided.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) Module(trackNum, lineNum int) (uint16, error) {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return 0, err
	}
	return note.Module + 1, nil
}

// SetModule sets the module number of the given note data to the value given.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) SetModule(trackNum, lineNum int, moduleNumber uint16) error {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return err
	}
	note.Module = moduleNumber + 1
	return nil
}

// Controller returns the specified controller index for the given note data for the track and line provided.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) Controller(trackNum, lineNum int) (uint16, error) {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return 0, err
	}
	return note.Controller - 1, nil
}

// SetController sets the specified controller index for the given note data for the track and line provided.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) SetController(trackNum, lineNum int, controllerNumber uint16) error {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return err
	}
	note.Controller = controllerNumber - 1
	return nil
}

// ControllerValue returns the controller value (XXYY) for the given note data for the track and line provided.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) ControllerValue(trackNum, lineNum int) (uint16, error) {
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return 0, err
	}
	return note.ControllerValue, nil
}

// SetControllerValue sets the controller value (XXYY) for the given note data for the track and line provided.
// If the function is unable to execute for whatever reason, the function returns an
// error code (and, if the Engine is initialized in debug mode (which is the default), the engine
// will print exactly what the error might be).
func (s PatternData) SetControllerValue(trackNum, lineNum int, value uint16) error {
	// TODO: Add a hexadecimal converter, a XX vs YY variant, etc.
	note, err := s.noteData(trackNum, lineNum)
	if err != nil {
		return err
	}
	note.ControllerValue = value
	return nil
}
