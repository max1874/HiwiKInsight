package asc

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/RedHiwiK/HiwiKInsight/internal/i18n"
	"github.com/RedHiwiK/HiwiKInsight/internal/store"
)

// announceDays limits sales messages to recent reports: a daily report usually arrives the
// next morning, and a server that was down for a few days still reports what it missed.
const announceDays = 7

// syncFailedMessage is the chat message for a sales sync that failed after a good one. Apple
// blocks the whole API until the Account Holder accepts an updated agreement, which happens
// a few times a year and is fixed on a web page, so that case says where.
func syncFailedMessage(err error) (subject, body string) {
	t := i18n.T
	reason := err.Error()
	if strings.Contains(reason, "AGREEMENT") || strings.Contains(reason, "PLA_NOT_ACCEPTED") {
		reason = t("Apple requires an updated agreement: the Account Holder accepts it at developer.apple.com/account.",
			"Apple 要求同意新版协议：Account Holder 到 developer.apple.com/account 点同意。")
	}
	return t("Sales report sync failed", "销售报表同步失败"),
		reason + "\n" + fmt.Sprintf(t("No sales messages until it recovers; then reports up to %d days old are still sent.",
			"恢复前不读销售报表、不发销售消息；恢复后补读，%d 天内的报表照常发。"), announceDays)
}

func syncRecoveredMessage(reports int) (subject, body string) {
	return i18n.T("Sales report sync recovered", "销售报表同步已恢复"),
		fmt.Sprintf(i18n.T("%d reports read.", "补读了 %d 份报表。"), reports)
}

// salesMessage is the chat message for one day's report: the purchases and refunds of apps
// that have no App Store server notification URL, whose sales are otherwise only seen here.
// names holds app names by bundle ID and product names by product ID. ok is false when
// there is nothing to say.
func salesMessage(period string, recs []store.SalesRecord, names map[string]string, live map[string]bool, currency string) (subject, body string, ok bool) {
	t := i18n.T
	var lines []string
	sales, refunds := 0, 0
	for _, r := range recs {
		if (r.Category != "iap" && r.Category != "subscription") || r.Units == 0 || r.ProceedsPerUnit == 0 || live[r.BundleID] {
			continue
		}
		var amount string
		if r.Proceeds != nil {
			amount = i18n.Money(*r.Proceeds, currency)
		} else {
			amount = i18n.Money(r.Units*r.ProceedsPerUnit, r.ProceedsCurrency)
		}
		line := fmt.Sprintf(t("%s · %s · %s · proceeds %s (customer paid %s)", "%s · %s · %s · 到手 %s（顾客付 %s）"),
			names[r.BundleID], cmp.Or(names[r.SKU], r.Title), r.Country, amount, i18n.Money(r.CustomerPrice*math.Abs(r.Units), r.CustomerCurrency))
		if n := int(r.Units); n > 0 {
			sales += n
		} else {
			refunds -= n
			line = t("Refund", "退款") + " · " + line
		}
		if n := math.Abs(r.Units); n > 1 {
			line += fmt.Sprintf(" ×%.0f", n)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "", "", false
	}
	subject = fmt.Sprintf(t("Sales report %s · %d sales", "销售报表 %s · %d 笔收入"), period, sales)
	if refunds > 0 {
		subject += fmt.Sprintf(t(", %d refunds", "，%d 笔退款"), refunds)
	}
	return subject, strings.Join(lines, "\n"), true
}
