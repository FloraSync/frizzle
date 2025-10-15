package kafka

import (
    "context"
    "fmt"
    "net"
    "strconv"
    "strings"
    "time"

    kgo "github.com/segmentio/kafka-go"
)

type Message struct {
	Topic     string
	Partition int
	Offset    int64
	Key       []byte
	Value     []byte
}

// Producer publishes messages to a topic.
type Producer interface {
	Publish(ctx context.Context, key, value []byte) error
	Close() error
}

// Consumer streams messages to out until ctx is done.
type Consumer interface {
	Consume(ctx context.Context, out chan<- Message) error
	Close() error
}

// Writer is a Producer backed by kafka-go Writer.
type Writer struct {
    w *kgo.Writer
}

func NewWriter(brokers []string, topic string) *Writer {
    return &Writer{w: &kgo.Writer{
        Addr:                   kgo.TCP(brokers...),
        Topic:                  topic,
        AllowAutoTopicCreation: false,
        BatchTimeout:           50 * time.Millisecond,
        RequiredAcks:           kgo.RequireOne,
        Balancer:               &kgo.LeastBytes{},
    }}
}

// NewWriterWithOptions allows customizing batch timeout.
func NewWriterWithOptions(brokers []string, topic string, batchTimeout time.Duration) *Writer {
    if batchTimeout <= 0 {
        batchTimeout = 50 * time.Millisecond
    }
    return &Writer{w: &kgo.Writer{
        Addr:                   kgo.TCP(brokers...),
        Topic:                  topic,
        AllowAutoTopicCreation: false,
        BatchTimeout:           batchTimeout,
        RequiredAcks:           kgo.RequireOne,
        Balancer:               &kgo.LeastBytes{},
    }}
}

func (w *Writer) Publish(ctx context.Context, key, value []byte) error {
	return w.w.WriteMessages(ctx, kgo.Message{Key: key, Value: value})
}

func (w *Writer) Close() error { return w.w.Close() }

// Reader is a Consumer backed by kafka-go Reader.
type Reader struct {
    r *kgo.Reader
}

func NewReader(brokers []string, groupID string, topics []string) *Reader {
    topic := ""
    if len(topics) > 0 {
        topic = topics[0]
    }
    return &Reader{r: kgo.NewReader(kgo.ReaderConfig{
        Brokers:       brokers,
        GroupID:       groupID,
        Topic:         topic,
        MinBytes:      1,
        MaxBytes:      10e6,
        QueueCapacity: 256,
    })}
}

// ReaderOptions controls low-level reader behavior.
type ReaderOptions struct {
    MinBytes       int
    MaxBytes       int
    MaxWait        time.Duration
    CommitInterval time.Duration
    StartOffset    int64 // use kgo.FirstOffset or kgo.LastOffset
}

// NewReaderWithOptions allows specifying low-latency defaults and start offset.
func NewReaderWithOptions(brokers []string, groupID string, topics []string, opt ReaderOptions) *Reader {
    topic := ""
    if len(topics) > 0 {
        topic = topics[0]
    }
    rc := kgo.ReaderConfig{
        Brokers:       brokers,
        GroupID:       groupID,
        Topic:         topic,
        MinBytes:      1,
        MaxBytes:      10e6,
        QueueCapacity: 256,
    }
    if opt.MinBytes > 0 { rc.MinBytes = opt.MinBytes }
    if opt.MaxBytes > 0 { rc.MaxBytes = opt.MaxBytes }
    if opt.MaxWait > 0 { rc.MaxWait = opt.MaxWait }
    if opt.CommitInterval > 0 { rc.CommitInterval = opt.CommitInterval }
    if opt.StartOffset == kgo.FirstOffset || opt.StartOffset == kgo.LastOffset { rc.StartOffset = opt.StartOffset }
    return &Reader{r: kgo.NewReader(rc)}
}

// Re-export offsets for convenience when mapping config.
const (
    FirstOffset = kgo.FirstOffset
    LastOffset  = kgo.LastOffset
)

func (r *Reader) Consume(ctx context.Context, out chan<- Message) error {
	defer close(out)
	for {
		m, err := r.r.FetchMessage(ctx)
		if err != nil {
			return err
		}
		out <- Message{Topic: m.Topic, Partition: m.Partition, Offset: m.Offset, Key: m.Key, Value: m.Value}
	}
}

func (r *Reader) Close() error { return r.r.Close() }

// Ready attempts to dial the first broker within timeout.
func Ready(ctx context.Context, brokers []string) bool {
	if len(brokers) == 0 {
		return false
	}
	first := strings.TrimSpace(brokers[0])
	d := net.Dialer{}
	if dl, ok := ctx.Deadline(); ok {
		d.Timeout = time.Until(dl)
	} else {
		d.Timeout = 2 * time.Second
	}
	conn, err := d.DialContext(ctx, "tcp", first)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// EnsureTopic creates a topic via the controller if missing.
func EnsureTopic(ctx context.Context, brokers []string, topic string, partitions, replication int) error {
	if len(brokers) == 0 {
		return fmt.Errorf("no brokers")
	}
	conn, err := kgo.DialContext(ctx, "tcp", strings.TrimSpace(brokers[0]))
	if err != nil {
		return err
	}
	defer conn.Close()
	controller, err := conn.Controller()
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port))
	admin, err := kgo.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer admin.Close()
	return admin.CreateTopics(kgo.TopicConfig{Topic: topic, NumPartitions: partitions, ReplicationFactor: replication})
}
