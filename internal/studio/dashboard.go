package studio

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

type summary struct {
	Day
	activeDays, longest int
}

func summarize(days []Day) summary {
	var result summary
	run := 0
	for _, v := range days {
		result.Words += v.Words
		result.Added += v.Added
		result.Deleted += v.Deleted
		result.Seconds += v.Seconds
		if v.active() {
			run++
			result.activeDays++
			result.longest = max(result.longest, run)
		} else {
			run = 0
		}
	}
	return result
}

func number(n int64) string { return i18n.FormatNumber(i18n.Locale(), n, i18n.NumberOptions{}) }

func rate(day Day) string {
	if day.Seconds == 0 {
		return "—"
	}
	return number(int64(math.Round(float64(day.Added) * 60 / float64(day.Seconds))))
}

const (
	allBooks    = ""
	last30Days  = "30d"
	last3Months = "3m"
	lastYear    = "1y"
)

func periodName(period string) string {
	switch period {
	case last30Days:
		return locales.StudioLast30Days()
	case last3Months:
		return locales.StudioLast3Months()
	default:
		return locales.StudioLastYear()
	}
}

// Use the local calendar date, without daylight-saving changes in day arithmetic.
func localDay() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func monthStart(day time.Time) time.Time {
	return day.AddDate(0, 0, 1-day.Day())
}

// The range ends today and excludes the corresponding date in the earlier month.
func periodDays(period string, today time.Time) int {
	if period == last30Days {
		return 30
	}
	months := 3
	if period == lastYear {
		months = 12
	}
	previous := today.AddDate(0, -months, 0)
	if previous.Day() != today.Day() {
		// AddDate rolls past a shorter month. Clamp to that month's last day.
		previous = previous.AddDate(0, 0, -previous.Day())
	}
	return int(today.Sub(previous) / (24 * time.Hour))
}

type calendarSelection struct {
	day, month *ui.Signal[time.Time]
}

func (pick calendarSelection) selectDay(date time.Time) {
	pick.day.Set(date)
	pick.month.Set(monthStart(date))
}

func Dashboard(db *sqlite.DB) {
	c := ui.Current()
	d.PageBar(locales.Statistics(), nil)
	selected := ui.NewSignal(allBooks)
	period := ui.NewSignal(last30Days)
	today := localDay()
	pick := calendarSelection{day: ui.NewSignal(today), month: ui.NewSignal(monthStart(today))}
	metric := ui.NewSignal(0)
	reload := ui.NewSignal(0)
	ui.Watch(c.WindowActive().Get, func(active, was bool) {
		if active && !was {
			reload.Update(func(i int) int { return i + 1 })
		}
	})
	ui.ScrollView().Style(s.Padding(16, 22, 16, 16), s.Gap(12)).Children(func() {
		ui.DynamicOn(reload.Get, func(int) {
			books, err := library.Books(db, false)
			if err != nil {
				showError(err)
				return
			}
			choices, byTitle := bookOptions(books)
			now := localDay()
			count := ui.NewMemo(func() int { return periodDays(period.Get(), now) })
			dates := func() string {
				return locales.StudioDateRange(now.AddDate(0, 0, 1-count.Get()), now)
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Icon(d.Icon("calendar")).Style(s.FontSize(16), s.TextColor(d.Secondary))
				ui.Text(dates).Style(caption)
				ui.Spacer()
				ui.SelectNamed(selected, choices, func(value string) string {
					if value == allBooks {
						return locales.StudioAllBooks()
					}
					if value == locales.StudioAllBooks() {
						return fmt.Sprintf("%s · %d", value, byTitle[value])
					}
					return value
				}).Label(locales.StudioBookFilter()).Style(choiceStyle, s.Width(144))
				ui.SelectNamed(period, []string{last30Days, last3Months, lastYear}, periodName).Label(locales.StudioPeriod()).Style(choiceStyle, s.Width(144))
			})
			ui.DynamicOn(selected.Get, func(name string) {
				bookID := byTitle[name]
				ui.Dynamic(func() {
					n := count.Get()
					days, err := writingDays(db, bookID, n, now)
					if err != nil {
						showError(err)
						ui.Button(locales.StudioReload()).Style(d.Ghost).OnClick(func() { reload.Update(func(i int) int { return i + 1 }) })
						return
					}
					total := summarize(days)
					overview(days, total)
					ui.Box().Style(s.Gap(12), s.Dynamic(func() s.Attr {
						if c.Size().Get().Width >= 1200 {
							return s.Columns(s.Tracks(s.Fr(1), s.Fixed(332)))
						}
						return s.Columns(s.Repeat(1, s.Fr(1)))
					})).Children(func() {
						trend(days, total, pick, metric)
						ui.Dynamic(func() {
							calendar(db, bookID, pick.month.Get(), pick)
						})
					})
					details(days, pick)
				})
			})
		})
	})
}

// Book titles need not be unique. Show a suffix only for ambiguous options.
func bookOptions(books []library.Book) ([]string, map[string]int64) {
	choices := []string{allBooks}
	ids := map[string]int64{allBooks: 0}
	for _, b := range books {
		name := b.Title
		for {
			if _, exists := ids[name]; !exists {
				break
			}
			name = fmt.Sprintf("%s · %d", name, b.ID)
		}
		ids[name] = b.ID
		choices = append(choices, name)
	}
	return choices, ids
}

func overview(days []Day, v summary) {
	size := ui.Current().Size()
	ui.Box().Label(locales.StudioOverview()).Style(d.Card, s.Padding(0), s.Dynamic(func() s.Attr {
		if size.Get().Width < 1100 {
			return s.Columns(s.Repeat(2, s.Fr(1)))
		}
		return s.Columns(s.Tracks(s.Fr(1.3), s.Fr(1), s.Fr(1), s.Fr(1)))
	})).Children(func() {
		stat := func(icon, title, value, unit, detail string) {
			ui.Column().Style(s.Padding(16), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Row().Style(caption, s.Gap(8)).Children(func() {
					ui.Icon(d.Icon(icon)).Style(s.FontSize(16))
					ui.Text(title)
				})
				ui.Row().Style(s.Gap(6), s.MinHeight(32), s.Align(s.Baseline)).Children(func() {
					ui.Text(value).Style(s.FontSize(25.71), s.FixedLineHeight(34.28), s.FontWeight(600))
					if unit != "" {
						ui.Text(unit).Style(compact, s.TextColor(d.Secondary))
					}
				})
				ui.Text(detail).Style(compact, s.TextColor(d.Secondary))
			})
		}
		n := int64(len(days))
		stat("clock", locales.StudioWritingTime(), duration(v.Seconds), "", locales.StudioDailyAverage(duration(max(min(v.Seconds, 1), v.Seconds/n))))
		stat("edit", locales.StudioWordsAdded(), number(v.Added), locales.StudioWordUnitForCount(int(v.Added)), locales.StudioDailyAverageWords(int((v.Added+n/2)/n)))
		stat("trending-up", locales.StudioNetWords(), number(v.Words), locales.StudioWordUnitForCount(int(v.Words)), locales.StudioDeletedWords(int(v.Deleted)))
		stat("bolt", locales.StudioAverageSpeed(), rate(v.Day), locales.StudioSpeedUnit(), locales.StudioRecordedDays(v.activeDays))
	})
}

func trend(days []Day, total summary, pick calendarSelection, metric *ui.Signal[int]) {
	palette := d.Appearance.Dashboard
	ui.Column().Label(locales.StudioTrend()).Style(d.Card, s.Gap(12), s.MinWidth(0)).Children(func() {
		ui.Row().Children(func() {
			ui.Text(locales.StudioTrend()).Style(heading)
			ui.Spacer()
			seg := ui.SegmentedBase(metric)
			seg.Group.Label(locales.StudioMetric()).Style(s.Padding(2), s.Radius(8), s.Background(palette.Segment.Color)).Children(func() {
				for _, label := range []string{locales.StudioTime(), locales.StudioAdded(), locales.StudioNet()} {
					seg.Segment().Label(label).Style(d.Colors, s.Radius(6), s.Padding(4, 12), compact, s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Text)),
						s.Checked(s.FontWeight(500), s.TextColor(d.Text), s.Background(d.Surface),
							s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: palette.SegmentShadow.Color}))).Children(func() { ui.Text(label) })
				}
			})
		})
		ui.Dynamic(func() {
			m := metric.Get()
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline), s.Margin(0, 0, 4)).Children(func() {
				ui.Text([]string{duration(total.Seconds), number(total.Added), number(total.Words)}[m]).Style(s.FontSize(21.43), s.FixedLineHeight(30), s.FontWeight(600))
				ui.Text([]string{locales.StudioTotalTime(), locales.StudioWordUnitForCount(int(total.Added)), locales.StudioWordUnitForCount(int(total.Words))}[m]).Style(compact, s.TextColor(d.Secondary))
				ui.Spacer()
				ui.Text([]string{locales.StudioMinuteUnit(), locales.StudioWordUnit(), locales.StudioWordUnit()}[m]).Style(meta)
			})
			dayChart(days, m, pick)
		})
	})
}

func dayChart(days []Day, m int, pick calendarSelection) {
	palette := d.Appearance.Dashboard
	n := len(days)
	values := make([]float64, n)
	labels := make([]string, n)
	for i, v := range days {
		values[i] = []float64{float64(v.Seconds) / 60, float64(v.Added), float64(v.Words)}[m]
		if i == n-1 {
			labels[i] = locales.StudioToday()
		} else if i%((n+5)/6) == 0 && i < n-2 {
			labels[i] = locales.StudioShortDate(v.Date)
		}
	}
	lo, hi := chart.Extent(values...)
	mag := math.Pow10(int(math.Log10(max(1, hi, -lo))))
	hi = math.Ceil(max(0, hi)/mag) * mag
	lo = math.Floor(min(0, lo)/mag) * mag
	empty := lo == hi
	x := chart.NewBand(labels...)
	y := chart.NewLinear(lo, hi)
	ticks := []chart.Tick{{At: 0, Label: "0"}}
	if !empty {
		middle := (hi + lo) / 2
		if lo < 0 && hi > 0 {
			middle = 0
		}
		ticks = make([]chart.Tick, 0, 3)
		for _, value := range []float64{lo, middle, hi} {
			label := i18n.FormatNumber(i18n.Locale(), value, i18n.NumberOptions{Notation: i18n.CompactShort, MaxFractionDigits: 1})
			ticks = append(ticks, chart.Tick{At: y.At(value), Value: value, Label: label})
		}
	}
	bottom := slices.DeleteFunc(x.Ticks(), func(t chart.Tick) bool { return t.Label == "" })
	chart.Plot(chart.Axes{Left: ticks, Bottom: bottom, Gap: 12, Label: func(side chart.Side, tick chart.Tick) {
		label := ui.Text(tick.Label).Style(compact, s.NoWrap(true), s.TextColor(d.Muted))
		if side == chart.Left {
			label.Style(s.Width(36), s.TextAlign(s.End))
		}
	}}, func(area ui.Element) {
		area.Label([]string{locales.StudioTimeChart(), locales.StudioAddedChart(), locales.StudioNetChart()}[m])
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			for _, tick := range ticks {
				py := chart.Y(r, tick.At)
				if tick.Value == 0 {
					p.Line(r.X, py, r.X+r.W, py, 1, d.Border)
				} else {
					line := (&ui.Path{}).MoveTo(r.X, py).LineTo(r.X+r.W, py).Dash(0, 3, 3)
					p.StrokePath(line, 1, palette.Grid.Color)
				}
			}
			if empty || m != 0 {
				return
			}
			var path ui.Path
			var px, py float32
			for i, v := range values {
				xi, yi := chart.X(r, x.At(i)), chart.Y(r, y.At(v))
				if i == 0 {
					path.MoveTo(xi, yi)
				} else {
					mid := (px + xi) / 2
					path.CubeTo(mid, py, mid, yi, xi, yi)
				}
				px, py = xi, yi
			}
			p.StrokePath(&path, 2, d.Primary)
			path.LineTo(px, r.Y+r.H).LineTo(chart.X(r, x.At(0)), r.Y+r.H).Close()
			p.FillPathGradient(&path, ui.LinearGradient{From: palette.AreaStart.Color, To: palette.AreaEnd.Color, Angle: 180})
		})
		if empty {
			title := locales.StudioNoWordChanges()
			if m == 0 {
				title = locales.StudioNoTime()
			}
			chart.Anchor(.5, .5, s.Center, s.Center, func() { ui.Text(title).Style(caption, s.NoWrap(true)) }).IgnoreInput(true)
		}
		for i, day := range days {
			band := chart.Rect(x.Band(i), chart.Span{Lo: 0, Hi: 1}).Group().Role(ui.RoleButton).Focusable().Checked(func() bool { return pick.day.Get() == day.Date }).
				OnClick(func() { pick.selectDay(day.Date) }).Style(d.Colors, s.Radius(2), s.Hover(s.Background(palette.BandHover.Color)))
			dayTooltip(band, day)
			// Keep date selection and tooltips even without a series to draw.
			if empty {
				continue
			}
			band.Style(s.Checked(s.Background(palette.BandSelected.Color))).Children(func() {
				if m == 0 {
					return
				}
				bar := chart.Rect(chart.Span{Lo: .5, Hi: 1}, y.Span(0, values[i])).Style(d.Colors, s.Width(s.Percent(66.6667)), s.MaxWidth(28), s.TranslatePercent(-50, 0))
				switch {
				case values[i] < 0:
					bar.Style(s.Radius(0, 0, 4, 4), s.Background(palette.Loss.Color), s.GroupHover(s.Background(palette.LossHover.Color)))
				case values[i] > 0:
					bar.Style(s.Radius(4, 4, 0, 0), s.Background(func() s.Color {
						if pick.day.Get() == day.Date {
							return d.Primary
						}
						return palette.Gain.Color
					}), s.GroupHover(s.Background(d.Primary)))
				default:
					bar.Style(s.Height(2), s.Y(-2), s.Background(d.Border))
				}
			})
		}
		if !empty && m == 0 {
			ui.DynamicOn(pick.day.Get, func(date time.Time) {
				i := int(date.Sub(days[0].Date) / (24 * time.Hour))
				if i < 0 || i >= len(days) {
					return
				}
				chart.Anchor(x.At(i), y.At(values[i]), s.Center, s.Center, func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Background(d.Primary), s.BorderColor(d.Surface), s.BorderWidth(2), s.Radius(4), s.Shadow(s.BoxShadow{Spread: 1, Color: d.Primary}))
				})
			})
		}
	}).Label(locales.StudioDailyTrend()).Style(s.Height(184.53), s.Grow(1), compact)
}

func dayTooltip(band ui.Element, day Day) {
	date, elapsed := day.Date.Format(time.DateOnly), duration(day.Seconds)
	label := locales.StudioDaySummary(date, elapsed, int(day.Added), int(day.Deleted), int(day.Words))
	ui.TooltipBase(band.Label(label), label, func(tip ui.Element) {
		tip.Material(glass.Glass{}).Style(d.Card, s.MinWidth(180), s.Padding(10, 14), s.Gap(5),
			s.FontSize(12), s.FixedLineHeight(17), s.TextColor(d.Text),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, .12)}, s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, .06)}))
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.Icon(d.Icon("calendar")).Style(s.FontSize(15), s.TextColor(d.Primary))
			ui.Text(date).Style(small, s.FontWeight(600))
			ui.Spacer()
			ui.Text(locales.StudioWeekday(day.Date)).Style(s.TextColor(d.Secondary))
		})
		ui.Divider().Style(d.Line, s.Margin(3, 0))
		row := func(name, value string) {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
				ui.Text(name).Style(s.TextColor(d.Secondary))
				ui.Text(value).Style(s.NoWrap(true), s.FontWeight(500))
			})
		}
		row(locales.StudioWritingTime(), elapsed)
		row(locales.StudioAdded(), locales.WordCount(int(day.Added)))
		row(locales.StudioDeleted(), locales.WordCount(int(day.Deleted)))
		net := locales.WordCount(int(day.Words))
		if day.Words > 0 {
			net = "+" + net
		}
		row(locales.StudioNet(), net)
	})
}

func calendar(db *sqlite.DB, bookID int64, first time.Time, pick calendarSelection) {
	last := first.AddDate(0, 1, -1)
	days, err := writingDays(db, bookID, last.Day(), last)
	if err != nil {
		showError(err)
		return
	}
	v := summarize(days)
	var longest int64
	for _, day := range days {
		longest = max(longest, day.Seconds)
	}
	ui.Column().Label(locales.StudioCalendar()).Style(d.Card, s.Gap(12), s.MinWidth(0)).Children(func() {
		ui.Row().Children(func() {
			ui.Text(locales.StudioCalendar()).Style(heading)
			ui.Spacer()
			ui.Text(locales.StudioActiveDays()).Style(compact, s.TextColor(d.Secondary), s.Margin(0, 6, 0, 0))
			ui.Text(locales.StudioActiveCount(v.activeDays, len(days))).Style(compact, s.TextColor(d.Text), s.FontWeight(500))
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
				ui.Text(fmt.Sprint(v.longest)).Style(s.FontSize(25.71), s.FixedLineHeight(34.28), s.FontWeight(600))
				ui.Text(locales.StudioLongestStreak(v.longest)).Style(compact, s.TextColor(d.Secondary))
			})
			ui.Spacer()
			iconButton("chevron-right", locales.StudioPreviousMonth(), 24, func() { pick.month.Set(first.AddDate(0, -1, 0)) }).Style(s.Rotate(180))
			ui.Text(locales.StudioMonth(first)).Style(small, s.Width(80), s.TextAlign(s.Center), s.FontWeight(500))
			iconButton("chevron-right", locales.StudioNextMonth(), 24, func() { pick.month.Set(first.AddDate(0, 1, 0)) })
		})
		// Only active days use the accent. Hover changes the fill without
		// fading the number or the selection ring.
		tones := d.Appearance.Dashboard.Calendar
		ui.Box().Label(locales.StudioDate()).Style(s.Columns(s.Repeat(7, s.Fr(1))), s.Gap(4)).Children(func() {
			offset := (int(first.Weekday()) + 6) % 7
			for i := range 7 {
				ui.Text(locales.StudioCalendarWeekday(first.AddDate(0, 0, i-offset))).Style(compact, s.TextColor(d.Muted), s.TextAlign(s.Center), s.Margin(0, 0, 4))
			}
			for range offset {
				ui.Box()
			}
			// Keep the chart and detail rows still as months change between four and six weeks.
			weeks := (offset + len(days) + 6) / 7
			height := 168/float32(weeks) - 4
			for _, day := range days {
				number := fmt.Sprint(day.Date.Day())
				key := day.Date.Format(time.DateOnly)
				tone := tones[0]
				if day.active() {
					ratio := float64(day.Seconds) / float64(max(longest, 1))
					for _, level := range tones[1:] {
						if ratio <= level.Max {
							tone = level
							break
						}
					}
				}
				ui.Button(number).Label(locales.StudioChooseDay(key)).Tooltip(locales.StudioCalendarDay(key, duration(day.Seconds), int(day.Added))).
					Checked(func() bool { return day.Date == pick.day.Get() }).OnClick(func() { pick.selectDay(day.Date) }).
					Style(d.Ghost, d.Motion, s.Padding(0), s.Height(height), s.Radius(5), compact, s.FontWeight(445),
						s.Background(tone.Fill.Color), s.TextColor(tone.Text.Color), s.Hover(s.Background(tone.Hover.Color), s.TextColor(tone.Text.Color)),
						s.Checked(s.FontWeight(600), s.Shadow(s.BoxShadow{Spread: 1, Color: d.Surface}, s.BoxShadow{Spread: 2, Color: d.Appearance.Dashboard.CalendarSelected.Color})))
			}
		})
		ui.Row().Label(locales.StudioLegend()).Style(s.Gap(4), compact, s.TextColor(d.Muted), s.Justify(s.End)).Children(func() {
			ui.Text(locales.StudioLess())
			for _, tone := range tones {
				ui.Box().Style(s.Width(10), s.Height(10), s.Radius(2), s.Background(tone.Fill.Color))
			}
			ui.Text(locales.StudioMore())
		})
	})
}

func details(days []Day, pick calendarSelection) {
	palette := d.Appearance.Dashboard
	ui.Column().Label(locales.StudioDetails()).Style(d.Card, s.Padding(0), s.Overflow(s.Clip)).Children(func() {
		ui.Text(locales.StudioDetails()).Style(heading, s.Padding(12, 16))
		cols := s.Of(s.Columns(s.Tracks(s.Fr(1.55), s.Fr(1.4), s.Fr(1), s.Fr(1), s.Fr(1.08), s.Fr(1.4))), s.Padding(10, 16), compact)
		ui.Box().Style(cols, s.Padding(8, 16), s.Background(palette.TableHead.Color), s.TextColor(d.Secondary)).Children(func() {
			ui.Text(locales.StudioDate())
			for _, h := range []string{locales.StudioWritingTime(), locales.StudioAdded(), locales.StudioDeleted(), locales.StudioNet(), locales.StudioSpeed()} {
				ui.Text(h).Style(s.TextAlign(s.End))
			}
		})
		for i, day := range slices.Backward(days) {
			weekday := locales.StudioWeekday(day.Date)
			if i == len(days)-1 {
				weekday = locales.StudioToday()
			}
			fg := d.Muted
			if day.active() {
				fg = d.Text
			}
			if i < len(days)-1 {
				ui.Divider().Style(s.Background(palette.Grid.Color))
			}
			ui.Box().Style(cols, d.Colors, s.Hover(s.Background(palette.RowHover.Color)), s.TextColor(fg), s.Background(func() s.Color {
				if day.Date == pick.day.Get() {
					return palette.RowSelected.Color
				}
				return s.Transparent
			})).
				Label(locales.StudioDetailsForDate(day.Date.Format(time.DateOnly))).OnClick(func() { pick.selectDay(day.Date) }).Children(func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(locales.StudioShortDate(day.Date))
					ui.Text(weekday).Style(micro, s.TextColor(d.Muted))
				})
				r := rate(day)
				if r != "—" {
					r = locales.StudioRate(r)
				}
				net := number(day.Words)
				if day.Words > 0 {
					net = "+" + net
				}
				for index, value := range []string{duration(day.Seconds), number(day.Added), number(day.Deleted), net, r} {
					label := ui.Text(value).Style(s.TextAlign(s.End))
					if index == 2 && day.active() {
						label.Style(s.TextColor(d.Secondary))
					}
				}
			})
		}
	})
}
