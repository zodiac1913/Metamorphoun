package service

import (
	"Metamorphoun/config"
	"fmt"
	"image"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

//New Way

func GetBackgroundNASA(imgItem config.Image) (image.Image, string, error) {
	//=====================================================Get Random Image from page
	background, year, month, day := calcDate()
	fmt.Println(background)
	// Generate final HTML string
	finalHTML := "https://apod.nasa.gov/apod/ap" + ("" + year) + month + day + ".html"
	//fmt.Sprintf("<iframe src=\"https://apod.nasa.gov/apod/ap%s%s%s.html\" id=\"apod\"></iframe>", year, month, day)

	fmt.Println(finalHTML)

	wppArray, wppErr := extractNASAImageURLs(finalHTML)
	if wppErr != nil {
		fmt.Println("Error: getting web urls on ", imgItem.Location, " for ", imgItem.Operation, " on ", wppErr.Error())
	}
	// //choose image to use
	if len(wppArray) < 1 {
		fmt.Println("Error: No img links found on page ")
		return nil, "", fmt.Errorf("%w: no image links found on APOD page %s", ErrBackgroundSourceRetry, finalHTML)
	}
	pic := wppArray[0]
	if !strings.HasPrefix(pic, "http") {
		pic = "https://apod.nasa.gov/apod/" + pic
	}
	bkgd, err := loadNASAImageFromURL(pic)
	if err != nil {
		fmt.Println("failed to fetch image from URL: %w", err)
		return nil, "", err
	}

	return bkgd, pic, nil
}

func loadNASAImageFromURL(url string) (image.Image, error) {
	// Fetch the image from the URL
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch image from URL: %w", err)
	}
	defer resp.Body.Close()
	// Decode the image
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}
	return img, nil
}
// nasaMaxWidth is the exclusive upper bound on the image width we will download.
const nasaMaxWidth = 1800

// pickSrcsetUnder returns the srcset URL with the greatest width descriptor
// strictly below maxW. If none qualify, it returns fallback.
func pickSrcsetUnder(srcset, fallback string, maxW int) string {
	best, bestW := "", 0
	for _, entry := range strings.Split(srcset, ",") {
		fields := strings.Fields(entry)
		if len(fields) != 2 || !strings.HasSuffix(fields[1], "w") {
			continue
		}
		w, err := strconv.Atoi(strings.TrimSuffix(fields[1], "w"))
		if err != nil || w >= maxW || w <= bestW {
			continue
		}
		best, bestW = fields[0], w
	}
	if best == "" {
		return fallback
	}
	return best
}

func extractNASAImageURLs(url string) ([]string, error) {
	// Step 1: Extract iframe src from the main page
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	var apodURLs, otherURLs []string
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			var src, srcset, alt string
			for _, a := range n.Attr {
				switch a.Key {
				case "src":
					src = a.Val
				case "srcset":
					srcset = a.Val
				case "alt":
					alt = a.Val
				}
			}
			isLogo := strings.Contains(strings.ToLower(alt), "logo") ||
				strings.Contains(src, "/themes/") ||
				strings.HasSuffix(strings.ToLower(src), ".svg")
			if src != "" && !isLogo &&
				!strings.HasPrefix(src, "data:") &&
				!strings.HasPrefix(src, "__PUBLIC__") {
				if strings.Contains(src, "/apod/") {
					// APOD picture: pick the largest srcset entry under the width cap
					apodURLs = append(apodURLs, pickSrcsetUnder(srcset, src, nasaMaxWidth))
				} else {
					otherURLs = append(otherURLs, src)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)

	return append(apodURLs, otherURLs...), nil
}

func calcDate() (string, string, string, string) {
	background := ""

	now := time.Now()

	// Minimum date: 1995-06-16 (adjusted for UTC)
	min := time.Date(1995, 6, 16, 0, 0, 0, 0, time.UTC)

	// Maximum date: Today (adjusted for UTC and 18:59:59.999)
	max := time.Date(now.Year(), now.Month(), now.Day(), 18, 59, 59, 999*int(time.Millisecond), time.UTC)

	// Adjust max for Eastern Time (subtract 5 hours)
	max = max.Add(-5 * time.Hour)

	// Generate random date within range
	randomDate := min.Add(time.Duration(rand.Int63n(int64(max.Sub(min)))))

	// Missing date range (1995-06-17 to 1995-06-19)
	missingMin := time.Date(1995, 6, 17, 0, 0, 0, 0, time.UTC)
	missingMax := time.Date(1995, 6, 19, 23, 59, 59, 999*int(time.Millisecond), time.UTC)

	// Regenerate random date if it falls in the missing range
	for randomDate.After(orEqual(missingMin, randomDate)) && randomDate.Before(orEqual(randomDate, missingMax)) {
		randomDate = min.Add(time.Duration(rand.Int63n(int64(max.Sub(min)))))
	}
	// Format date components with zero-padding
	year := strconv.Itoa(randomDate.Year() % 100)
	month := strconv.Itoa(int(randomDate.Month())) // Convert month to string
	day := strconv.Itoa(randomDate.Day())          // Convert day to string

	// Zero-pad month and day if necessary
	if len(month) == 1 {
		month = "0" + month
	}
	if len(day) == 1 {
		day = "0" + day
	}
	return background, year, month, day
}

// Helper function to handle time comparisons where either operand might be nil
func orEqual(t1, t2 time.Time) time.Time {
	if t1.IsZero() {
		return t2
	}
	return t1
}
