package main

import (
	"fmt"
	"os"

	"github.com/solarlune/sunvoxgo"
)

func main() {

	engine, err := sunvoxgo.Init(nil)

	if err != nil {
		panic(err)
	}

	slot, err := engine.NewChannel("music")
	if err != nil {
		panic(err)
	}

	engine.NewChannel("music")

	engine.ChannelFind("music", sunvoxgo.ChannelFindAny, false)

	slot.LoadFromFS(os.DirFS("./"), "assets/CityStatesOfGENOW.sunvox")
	// channel.LoadFileFromPath("/home/solarlune/Documents/Projects/Go/games/3dCollectathonPlatformer/resources/bgm/split_into_thirds.sunvox")
	slot.PlayFromBeginning()

	for slot.IsPlaying() {

		command := " "
		fmt.Println("")
		fmt.Println("Enter any of the following commands to change music playback:")
		fmt.Println("s+ : Speed up | s- : Speed down | q : Quit | p+ : Pitch up | p- : Pitch down | d : Play just the faster breakdown | r : Return to the entire song")
		fmt.Println("____")
		fmt.Print("> ")
		fmt.Scanln(&command)
		switch command {
		case "s+":
			slot.SetBPM(slot.BPM() * 1.2)
			fmt.Println("BPM sped up by 20%")
		case "s-":
			slot.SetBPM(slot.BPM() * 0.8)
			fmt.Println("BPM slowed down by 20%")
		case "q":
			slot.Stop()
			fmt.Println("Playback stopped")
		case "p+":
			slot.ForEachPattern(func(p *sunvoxgo.Pattern) bool {

				// If the pattern's in the drum lane, or a clone,
				// we don't need to pitch it
				if p.Y() < 0 || p.IsClone() {
					return true
				}

				patternData, err := p.Data()
				if err != nil {
					panic(err) // Should never happen
				}

				for line := range patternData.LineCount() {
					for track := range patternData.TrackCount() {
						noteValue, _ := patternData.Note(track, line)
						// 128 and above are note commands, like note off.
						if noteValue < 128 {
							patternData.SetNote(track, line, noteValue+1)
						}
					}
				}
				return true
			})
			fmt.Println("Song pitched up by 1 semitone")
		case "p-":
			slot.ForEachPattern(func(p *sunvoxgo.Pattern) bool {

				if p.Y() < 0 || p.IsClone() {
					return true
				}

				patternData, err := p.Data()
				if err != nil {
					panic(err) // Should never happen
				}
				// Skip drums that are above the main melody in the project file
				if p.Y() < 0 {
					return true
				}

				for line := range patternData.LineCount() {
					for track := range patternData.TrackCount() {
						noteValue, _ := patternData.Note(track, line)
						if noteValue < 128 {
							patternData.SetNote(track, line, noteValue-1)
						}
					}
				}
				return true
			})
			fmt.Println("Song pitched down by 1 semitone")

		case "d":
			slot.SetCustomLoop(512, 768)
			slot.PlayFromBeginning()
		case "r":
			slot.ResetCustomLoop()
			slot.PlayFromBeginning()

		default:
			fmt.Println("Command '" + command + "' is not recognized")
		}
	}

}
