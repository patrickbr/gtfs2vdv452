// Copyright 2016 Patrick Brosi
// Authors: info@patrickbrosi.de

//
// Use of this source code is governed by a GPL v2
// license that can be found in the LICENSE file

package main

import (
	"fmt"
	"github.com/patrickbr/gtfsparser"
	"github.com/patrickbr/gtfsparser/gtfs"
	flag "github.com/spf13/pflag"
	"math"
	"os"
	"path"
	"strings"
	"strconv"
	"github.com/patrickbr/vdv452writer"
	"github.com/patrickbr/vdv452parser"
	"github.com/patrickbr/vdv452parser/vdv452"
	"github.com/patrickbr/gtfstidy/processors"
)

type StopPair struct {
	from uint
	to uint
}

func trunc(s string, maxLen int) string {
    runes := []rune(s)
    if len(runes) <= maxLen {
        return s
    }
    return string(runes[0:maxLen])
}

var DEG_TO_RAD float64 = 0.017453292519943295769236907684886127134428718885417254560

var fahrtGruppCount int = 0

// Calculate the distance in meter between two lat,lng pairs
func haversine(latA float64, lonA float64, latB float64, lonB float64) float64 {
	latA = latA * DEG_TO_RAD
	lonA = lonA * DEG_TO_RAD
	latB = latB * DEG_TO_RAD
	lonB = lonB * DEG_TO_RAD

	dlat := latB - latA
	dlon := lonB - lonA

	sindlat := math.Sin(dlat / 2)
	sindlon := math.Sin(dlon / 2)

	a := sindlat*sindlat + math.Cos(latA)*math.Cos(latB)*sindlon*sindlon

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return c * 6378137.0
}

func getFahrzeitGruppe(op uint64, fahrzeiten map[StopPair]int, haltezeiten map[uint]int, feed *vdv452parser.VDV452) int {
	fahrMatch := false
	waitMatch := false

	for id, times := range feed.TravelTimes {
		opDep := id / 1000000000
		gruppe := id - opDep * 1000000000

		if op != opDep {
			continue
		}

		for pair, sec := range fahrzeiten {
			ft := uint64(1*100000000000000) + uint64(pair.from)*100000000 + 1*1000000 + uint64(pair.to)

			if secPres, ok := times[ft]; ok && sec == secPres {
				fahrMatch = true
			} else {
				fahrMatch = false
				break
			}
		}

		if _, ok := feed.WaitTimes[gruppe]; !ok {
			fahrMatch = false
			waitMatch = false
			continue;
		}

		for sid, sec := range haltezeiten {
			ft := uint64(1*1000000) + uint64(sid)

			if secPres, ok := feed.WaitTimes[gruppe][ft]; ok && sec == secPres {
				waitMatch = true
			} else {
				waitMatch = false
				break
			}
		}

		if fahrMatch && waitMatch {
			return int(gruppe)
		} else {
			fahrMatch = false
			waitMatch = false
		}
	}

	fahrtGruppCount += 1

	feed.TravelTimes[uint64(op) * 1000000000 + uint64(fahrtGruppCount)] = make(map[uint64]int)
	feed.WaitTimes[uint64(fahrtGruppCount)] = make(map[uint64]int)

	for pair, sec := range fahrzeiten {
		ft := uint64(1*100000000000000) + uint64(pair.from)*uint64(100000000) + uint64(1*1000000) + uint64(pair.to)
		feed.TravelTimes[uint64(op) * 1000000000 + uint64(fahrtGruppCount)][uint64(ft)] = sec
	}

	for id, sec := range haltezeiten {
		ft := 1*1000000 + id
		feed.WaitTimes[uint64(fahrtGruppCount)][uint64(ft)] = sec
	}

	return fahrtGruppCount
}

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "gtfs2vdv452 - (C) 2016-2024 by P. Brosi <info@patrickbrosi.de>\n\nUsage:\n\n  %s [<options>] <input GTFS>\n\nAllowed options:\n\n", os.Args[0])
		flag.PrintDefaults()
	}

	help := flag.BoolP("help", "?", false, "this message")
	divaProj := flag.StringP("diva-proj", "", "+proj=tmerc +lat_0=0 +lon_0=9 +k=1 +x_0=3500000 +y_0=0 +ellps=bessel +towgs84=584.8,67.0,400.3,0.105,0.013,-2.378,10.29 +units=m +no_defs", "projection used for DIVA POS_X and POS_Y in REC_FP, default is Gauss-Krüger Zone 3")
	outputPath := flag.StringP("output", "o", "vdv452-out", "gtfs output directory or zip file (must end with .zip)")
	flag.Parse()

	if *help {
		flag.Usage()
		return
	}

	gtfspaths := flag.Args()

	if len(gtfspaths) == 0 {
		fmt.Fprintln(os.Stderr, "No GTFS location specified, see --help")
		os.Exit(1)
	}

	// defer func() {
		// if r := recover(); r != nil {
			// fmt.Fprintln(os.Stderr, "Error:", r)
		// }
	// }()

	gtfsfeed := gtfsparser.NewFeed()
	var e error

	for i, gtfsPath := range gtfspaths {
		fmt.Fprintf(os.Stdout, "Parsing GTFS feed in '%s' ...", gtfsPath)
		if len(gtfspaths) > 1 {
			prefix := strconv.FormatInt(int64(i), 10) + "#"
			e = gtfsfeed.PrefixParse(gtfsPath, prefix)
		} else {
			e = gtfsfeed.Parse(gtfsPath)
		}
		if e != nil {
			break
		}
	}

	fmt.Fprintf(os.Stdout, "... done\n")

	if e != nil {
		fmt.Fprintf(os.Stderr, "\nError while parsing GTFS feed:\n")
		fmt.Fprintln(os.Stderr, e.Error())
		fmt.Fprintln(os.Stdout, "\nYou may want to try running gtfstidy with --fix for error fixing / skipping. See --help for details.")
		os.Exit(1)
	}

	feedStartDate := gtfs.Date{}
	feedEndDate := gtfs.Date{}

	for _, t := range gtfsfeed.Trips {
		feedStartDate = t.Service.GetFirstDefinedDate()
		feedEndDate = t.Service.GetLastDefinedDate()
		break
	}

	for _, t := range gtfsfeed.Trips {

		if t.Service.GetFirstDefinedDate().GetTime().Before(feedStartDate.GetTime()) {
			feedStartDate = t.Service.GetFirstDefinedDate()
		}

		if t.Service.GetLastDefinedDate().GetTime().After(feedEndDate.GetTime()) {
			feedEndDate = t.Service.GetLastDefinedDate()
		}
	}

	feed := vdv452parser.NewVDV452(*divaProj, 0)

	if len(gtfsfeed.FeedInfos) > 0 {
		feed.Validity = int(feedStartDate.Year()) * 10000 + int(feedStartDate.Month()) * 100 + int(feedStartDate.Day())
		feed.BaseVersion = feed.Validity
		feed.BaseVersionText = gtfsfeed.FeedInfos[0].Version
	}

	nonoverlapper := processors.ServiceNonOverlapper{DayNames : []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}, YearWeekName : "KW"}
	nonoverlapper.Run(gtfsfeed)

	serviceIdCount := uint64(0)
	serviceMap := make(map[*gtfs.Service]uint64)

	for id, service := range gtfsfeed.Services {
		serviceIdCount += 1

		feed.DayTypes[serviceIdCount] = &vdv452.DayType{DayTypeNo: int(serviceIdCount), OperatingDays: make(map[uint64]vdv452.Void, 0), DayTypeDesc: id}
		serviceMap[service] = serviceIdCount

		start := service.GetFirstDefinedDate()
		end := service.GetLastDefinedDate()
		for d := start; !d.GetTime().After(end.GetTime()); d = d.GetOffsettedDate(1) {
			if service.IsActiveOn(d) {
				day := uint64(d.Year()) * 10000 +uint64(d.Month()) * 100 + uint64(d.Day())
				feed.DayTypes[serviceIdCount].OperatingDays[day] = vdv452.Void{}
			}
		}
	}

	stopMap := make(map[string]uint, 0)
	stopIdCount := uint(100000)

	parentCount := make(map[*gtfs.Stop]uint, 0)

	// write child stops
	for sid, stop := range gtfsfeed.Stops {
		if stop.Location_type != 0 {
			continue
		}
		s := new(vdv452.Stop)

		// 1 = Haltepunkt
		s.Point_Type = int8(1)
		s.Point_No = stopIdCount

		stopMap[sid] = stopIdCount
		stopIdCount += 1

		if stop.Parent_station != nil {
			if _, ok :=parentCount[stop.Parent_station]; !ok {
				parentCount[stop.Parent_station] = 0
			}

			if _, ok :=stopMap[stop.Parent_station.Id]; !ok {
				stopMap[stop.Parent_station.Id] = stopIdCount
				stopIdCount += 1
			}

			parentCount[stop.Parent_station] = 	parentCount[stop.Parent_station] + 1
			s.Stop_Point_No = parentCount[stop.Parent_station]
		} else {
			s.Stop_Point_No =  1
		}

		feed.Stops[uint64(s.Point_Type)*7000000+uint64(s.Point_No)] = s
	}

	for sid, stop := range gtfsfeed.Stops {
		if stop.Location_type != 0 {
			continue
		}
		s := new(vdv452.Stop)
		// 1 = Haltepunkt
		s.Point_Type = int8(1)

		s.Point_No = stopMap[sid]

		if stop.Parent_station != nil && stop.Name != stop.Parent_station.Name && strings.HasPrefix(stop.Name, stop.Parent_station.Name) && len(strings.Replace(stop.Name, stop.Parent_station.Name, "", 1)) > 4 {
			s.Point_Desc = trunc(strings.Replace(stop.Name, stop.Parent_station.Name, "", 1), 40)
		} else {
			s.Point_Desc = trunc(stop.Name, 40)
		}

		s.Stop_No_International = stop.Id

		if stop.Parent_station != nil {
			s.Stop_No = stopMap[stop.Parent_station.Id]
			s.Stop_Type = int8(1)  // 1: Haltepunkt
			s.Stop_Abbr = strconv.Itoa(int(s.Stop_No))

			s.Stop_Desc = trunc(stop.Parent_station.Name, 40)
		} else {
			s.Stop_No = stopIdCount
			s.Stop_Type = int8(1)  // 1: Haltepunkt
			s.Stop_Abbr = strconv.Itoa(int(s.Stop_No))
			stopIdCount += 1
			s.Stop_Desc = s.Point_Desc
			s.Stop_No_International = stop.Id
		}

		s.Longitude = stop.Lon
		s.Latitude = stop.Lat

		if sEx, ok := feed.Stops[uint64(s.Point_Type)*7000000+uint64(s.Point_No)]; ok {
			sEx.Point_Type = s.Point_Type
			sEx.Point_No = s.Point_No
			sEx.Point_Desc = s.Point_Desc
			sEx.Stop_No =s.Stop_No
			sEx.Stop_Type = s.Stop_Type
			sEx.Stop_Abbr = s.Stop_Abbr
			sEx.Stop_Desc = s.Stop_Desc
			sEx.Longitude = s.Longitude
			sEx.Latitude = s.Latitude
			sEx.Stop_No_International = s.Stop_No_International
		} else {
			feed.Stops[uint64(s.Point_Type)*7000000+uint64(s.Point_No)] = s
		}
	}

	agencyMap := make(map[string]uint, 0)
	agencyIdCount := uint(0)

	for aid, agency := range gtfsfeed.Agencies {
		op := new(vdv452.OperatingDepartment)
		agencyIdCount += 1
		agencyMap[aid] = agencyIdCount
		feed.Network[uint16(agencyIdCount)] = make(map[uint64]int)
		op.OpDepNo = int(agencyIdCount)

		op.OpDepDesc = agency.Name
		op.OpDepAbbr = agency.Id

		feed.OperatingDepartments[uint64(agencyIdCount)] = op

		co := new(vdv452.Company)
		co.CompanyNo = int(agencyIdCount)

		co.CompanyAbbr = agency.Id
		co.BusinessAreaDesc = agency.Name

		feed.Companies[uint64(agencyIdCount)] = co
	}

	routeIdCount := uint(1000)

	blockMap := make(map[string]uint, 0)
	blockIdCount := uint(0)

	tripIdCount := uint(0)

	destinations := make(map[string]uint64)
	destIdCount := uint64(0)

	routeTrips := make(map[*gtfs.Route][]*gtfs.Trip)

	uniqueRoutes := make(map[string][]*gtfs.Route)

	for _, route := range gtfsfeed.Routes {
		routeTrips[route] = make([]*gtfs.Trip, 0)
		uniqueRoutes[route.Short_name] = append(uniqueRoutes[route.Short_name], route)
	}

	for _, trip := range gtfsfeed.Trips {
		if len(trip.StopTimes) == 0 {
			continue
		}
		routeTrips[trip.Route] = append(routeTrips[trip.Route], trip)
	}

	for shortName, routes := range uniqueRoutes {
		for i, route := range routes {
			routeIdCount +=1

			routeNo := uint(100)

			routeShortName := shortName

			if len(routes) > 1 {
				routeShortName += "." + strconv.Itoa(i)

				if len(routeShortName) > 6 {
					routeShortName = strconv.Itoa(int(routeIdCount))
				}
			}

			for _, trip := range routeTrips[route] {
				fahrzeiten := make(map[StopPair]int)
				haltezeiten := make(map[uint]int)

				tripDest := uint64(0)

				if trip.Headsign != nil && len(*trip.Headsign) > 0 {
					if destId, ok := destinations[*trip.Headsign];ok {
						tripDest = destId
					} else {
						destIdCount += 1
						destinations[*trip.Headsign] = destIdCount

						feed.Destinations[destIdCount] = &vdv452.Destination{destIdCount, strconv.Itoa(int(destIdCount)), (*trip.Headsign), (*trip.Headsign), strconv.Itoa(int(destIdCount))}
						tripDest = destIdCount
					}
				}

				for i := 1; i < len(trip.StopTimes); i++ {
					haltezeiten[stopMap[trip.StopTimes[i].Stop().Id]] = trip.StopTimes[i].Departure_time().SecondsSinceMidnight() - trip.StopTimes[i].Arrival_time().SecondsSinceMidnight()
				}

				for i := 1; i < len(trip.StopTimes); i++ {
					from := trip.StopTimes[i-1]
					to := trip.StopTimes[i]

					sec := to.Arrival_time().SecondsSinceMidnight() - from.Departure_time().SecondsSinceMidnight()
					fahrzeiten[StopPair{stopMap[from.Stop().Id], stopMap[to.Stop().Id]}] = sec

					ft := uint64(1*100000000000000) + uint64(stopMap[from.Stop().Id])*100000000 + 1*1000000 + uint64(stopMap[to.Stop().Id])
					feed.Network[uint16(agencyMap[route.Agency.Id])][ft] = int(haversine(float64(from.Stop().Lat), float64(from.Stop().Lon), float64(to.Stop().Lat), float64(to.Stop().Lon)))
				}

				l := new (vdv452.Line)
				l.OpDepNo = int(agencyMap[route.Agency.Id])

				fahrzeitGruppe := getFahrzeitGruppe(uint64(l.OpDepNo), fahrzeiten, haltezeiten, feed)

				l.LineNo = int(routeIdCount)
				l.RouteAbbr = strconv.Itoa(int(routeNo))
				l.RouteNo = int(routeNo)
				l.LineAbbr = trunc(routeShortName, 6)

				if len(route.Long_name) > 0 {
					l.LineDesc = trunc(route.Long_name + " " + route.Desc, 40)
				} else {
					l.LineDesc = trunc(route.Short_name + " " + route.Desc, 40)
				}
				l.Direction = int(trip.Direction_id + 1)
				l.RouteType = 1

				for _, st := range trip.StopTimes  {
					var rs vdv452.RouteSequence

					// default is tripdest
					stopDest := tripDest

					if st.Headsign() != nil && len(*st.Headsign()) > 0 {
						if destId, ok := destinations[*st.Headsign()];ok {
							stopDest = destId
						} else {
							destIdCount += 1
							destinations[*st.Headsign()] = destIdCount

							feed.Destinations[destIdCount] = &vdv452.Destination{destIdCount, strconv.Itoa(int(destIdCount)), (*st.Headsign()), (*st.Headsign()), strconv.Itoa(int(destIdCount))}
							stopDest = destIdCount
						}
					}

					rs.SequenceNo  = st.Sequence() + 1
					rs.PointType  = 1
					rs.PointNo =  int(stopMap[st.Stop().Id])

					rs.DestNo =  int(stopDest)
					rs.LineNode = true
					rs.Productive  = true
					rs.NoBoarding = st.Pickup_type() == 1
					rs.NoAlighting = st.Drop_off_type() == 1
					rs.RequestStop = st.Pickup_type() > 1 || st.Drop_off_type() > 1

					l.Sequence = append(l.Sequence, rs)
				}

				// check if route variant is already present
				present := false
				for _, line := range feed.Lines {
					if l.LineNo != line.LineNo {
						continue
					}

					if l.OpDepNo != line.OpDepNo {
						continue
					}

					if l.Direction != line.Direction {
						continue
					}

					if l.LineAbbr != line.LineAbbr {
						continue
					}

					if l.LineDesc != line.LineDesc {
						continue
					}

					if l.RouteType != line.RouteType {
						continue
					}

					if len(l.Sequence) != len(line.Sequence) {
						continue
					}

					seqEq := true

					for i, _ := range l.Sequence {
						seqEq = false
						if l.Sequence[i].SequenceNo != line.Sequence[i].SequenceNo {
							break
						}

						if l.Sequence[i].PointType != line.Sequence[i].PointType {
							break
						}

						if l.Sequence[i].PointNo != line.Sequence[i].PointNo {
							break
						}

						if l.Sequence[i].DestNo != line.Sequence[i].DestNo {
							break
						}

						if l.Sequence[i].LineNode != line.Sequence[i].LineNode {
							break
						}

						if l.Sequence[i].Productive != line.Sequence[i].Productive {
							break
						}

						if l.Sequence[i].NoBoarding != line.Sequence[i].NoBoarding {
							break
						}

						if l.Sequence[i].NoAlighting != line.Sequence[i].NoAlighting {
							break
						}

						if l.Sequence[i].RequestStop != line.Sequence[i].RequestStop {
							break
						}

						seqEq = true
					}

					if seqEq {
						present = true
						l = line
						break
					}
				}

				if !present {
					lineId := fmt.Sprintf("%06d", l.LineNo) + "." + l.RouteAbbr
					feed.Lines[lineId] = l

					// route no is now used...
					routeNo += 1
				}


				tripIdCount += 1

				j := new(vdv452.Journey)
				j.JourneyNo = uint64(tripIdCount)
				j.DepartureTime = (trip.StopTimes[0].Departure_time().SecondsSinceMidnight())
				j.LineNo = int(routeIdCount)
				j.RouteAbbr = l.RouteAbbr
				j.DayTypeNo = int(serviceMap[trip.Service])
				j.JourneyType = 1
				j.TimingGroupNo = fahrzeitGruppe

				j.BlockNo = 0

				if false && trip.Block_id != nil && len(*trip.Block_id) > 0 {
					if _, ok := blockMap[*trip.Block_id]; !ok {
						blockIdCount += 1
						blockMap[*trip.Block_id] = blockIdCount
					}

					j.BlockNo = int(blockMap[*trip.Block_id])
				}

				j.TrainNo = 0

				feed.Journeys[j.JourneyNo] = j
			}
		}
	}

	fmt.Fprintf(os.Stdout, " done.\n")
	fmt.Fprintf(os.Stdout, "Outputting VDV 452 to '%s'...", *outputPath)

	if _, err := os.Stat(*outputPath); os.IsNotExist(err) {
		if path.Ext(*outputPath) == ".zip" {
			fmt.Println("ZIP output not yet supported")
		} else {
			os.Mkdir(*outputPath, os.ModePerm)
		}
	}

	w := vdv452writer.NewWriter(*outputPath)
	e = w.Write(feed)

	if e != nil {
		fmt.Fprintf(os.Stderr, "\nError while writing VDV 452 in '%s':\n ", *outputPath)
		fmt.Fprintln(os.Stderr, e.Error())
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, " done.\n")
}
