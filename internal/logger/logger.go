package logger

import (
	"github.com/sirupsen/logrus"

	logger_util "github.com/free5gc/util/logger"
)

var (
	Log          *logrus.Logger
	NfLog        *logrus.Entry
	MainLog      *logrus.Entry
	InitLog      *logrus.Entry
	CfgLog       *logrus.Entry
	CtxLog       *logrus.Entry
	SBILog       *logrus.Entry
	ProcLog      *logrus.Entry
	ConsLog      *logrus.Entry
	GinLog       *logrus.Entry
	NotifierLog  *logrus.Entry
	CollectorLog *logrus.Entry
	AnlfLog      *logrus.Entry
	MtlfLog      *logrus.Entry
	BackendLog   *logrus.Entry
)

func init() {
	fieldsOrder := []string{
		logger_util.FieldNF,
		logger_util.FieldCategory,
	}

	Log = logger_util.New(fieldsOrder)
	NfLog = Log.WithField(logger_util.FieldNF, "NWDAF")

	MainLog = NfLog.WithField(logger_util.FieldCategory, "Main")
	InitLog = NfLog.WithField(logger_util.FieldCategory, "Init")
	CfgLog = NfLog.WithField(logger_util.FieldCategory, "CFG")
	CtxLog = NfLog.WithField(logger_util.FieldCategory, "CTX")
	SBILog = NfLog.WithField(logger_util.FieldCategory, "SBI")
	ProcLog = NfLog.WithField(logger_util.FieldCategory, "Proc")
	ConsLog = NfLog.WithField(logger_util.FieldCategory, "Consumer")
	GinLog = NfLog.WithField(logger_util.FieldCategory, "GIN")
	NotifierLog = NfLog.WithField(logger_util.FieldCategory, "Notifier")
	CollectorLog = NfLog.WithField(logger_util.FieldCategory, "Collector")
	AnlfLog = NfLog.WithField(logger_util.FieldCategory, "AnLF")
	MtlfLog = NfLog.WithField(logger_util.FieldCategory, "MTLF")
	BackendLog = NfLog.WithField(logger_util.FieldCategory, "Backend")
}
