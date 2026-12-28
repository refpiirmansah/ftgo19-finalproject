package client

import (
	"fmt"
	"inquiry-service/internal/domain"
	"net/smtp"
	"os"
)

type smtpSender struct {
	host string
	port string
	user string
	pass string
	from string
}

func NewSMTPSenderFromEnv() domain.EmailSender {
	return &smtpSender{
		host: os.Getenv("SMTP_HOST"),
		port: os.Getenv("SMTP_PORT"),
		user: os.Getenv("SMTP_USER"),
		pass: os.Getenv("SMTP_PASS"),
		from: os.Getenv("SMTP_FROM"),
	}
}

func (s *smtpSender) Send(to, subject, body string) error {
	if s.host == "" || s.port == "" || s.user == "" || s.pass == "" || s.from == "" {
		return fmt.Errorf("smtp configuration is incomplete")
	}

	addr := fmt.Sprintf("%s:%s", s.host, s.port)
	auth := smtp.PlainAuth("", s.user, s.pass, s.host)

	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s\r\n", s.from, to, subject, body,)

	return smtp.SendMail(addr, auth, s.from, []string{to}, []byte(msg)) 
}