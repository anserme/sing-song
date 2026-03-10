package service

import (
	"context"
	"net"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// ==================== TCP 连接限速 ====================

// rateConn TCP 连接限速包装，Read 限下行，Write 限上行
type rateConn struct {
	net.Conn
	ctx      context.Context
	up, down *tokenBucket
}

// newRateConn 创建限速 TCP 连接
func newRateConn(ctx context.Context, c net.Conn, up, down *tokenBucket) net.Conn {
	return &rateConn{Conn: c, ctx: ctx, up: up, down: down}
}

// Read 限制下行流量
func (c *rateConn) Read(p []byte) (int, error) {
	if c.down == nil {
		return c.Conn.Read(p)
	}
	max := len(p)
	avail := c.down.available()
	if avail <= 0 {
		if err := c.down.waitN(c.ctx, 1); err != nil {
			return 0, err
		}
		avail = c.down.available()
		if avail <= 0 {
			avail = 1
		}
	}
	if avail < max {
		max = avail
	}
	n, err := c.Conn.Read(p[:max])
	if n < max {
		c.down.refund(max - n)
	}
	return n, err
}

// Write 限制上行流量
func (c *rateConn) Write(p []byte) (int, error) {
	if c.up == nil {
		return c.Conn.Write(p)
	}
	total := 0
	for total < len(p) {
		chunk := len(p) - total
		avail := c.up.available()
		if avail <= 0 {
			if err := c.up.waitN(c.ctx, 1); err != nil {
				return total, err
			}
			avail = c.up.available()
			if avail <= 0 {
				avail = 1
			}
		}
		if chunk > avail {
			chunk = avail
		}
		n, err := c.Conn.Write(p[total : total+chunk])
		total += n
		if n < chunk {
			c.up.refund(chunk - n)
		}
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// ==================== UDP 连接限速 ====================

// ratePacketConn UDP 连接限速包装，up 限入向，down 限出向
type ratePacketConn struct {
	N.PacketConn
	ctx      context.Context
	up, down *tokenBucket
}

// newRatePacketConn 创建限速 UDP 连接
func newRatePacketConn(ctx context.Context, pc N.PacketConn, up, down *tokenBucket) N.PacketConn {
	return &ratePacketConn{PacketConn: pc, ctx: ctx, up: up, down: down}
}

// ReadPacket 限制入向流量
func (pc *ratePacketConn) ReadPacket(b *buf.Buffer) (dest M.Socksaddr, err error) {
	dest, err = pc.PacketConn.ReadPacket(b)
	if err != nil || pc.up == nil {
		return dest, err
	}
	if n := b.Len(); n > 0 {
		if wErr := pc.up.waitN(pc.ctx, n); wErr != nil {
			return dest, wErr
		}
	}
	return dest, nil
}

// WritePacket 限制出向流量
func (pc *ratePacketConn) WritePacket(b *buf.Buffer, dest M.Socksaddr) error {
	if pc.down != nil {
		if n := b.Len(); n > 0 {
			if err := pc.down.waitN(pc.ctx, n); err != nil {
				return err
			}
		}
	}
	if err := pc.PacketConn.WritePacket(b, dest); err != nil {
		if pc.down != nil {
			pc.down.refund(b.Len())
		}
		return err
	}
	return nil
}

// ReadFrom 限制入向流量，仅当底层支持 NetPacketReader 时可用
func (pc *ratePacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	npr, ok := pc.PacketConn.(N.NetPacketReader)
	if !ok {
		return 0, nil, net.ErrWriteToConnected
	}
	n, addr, err := npr.ReadFrom(p)
	if err != nil || pc.up == nil || n <= 0 {
		return n, addr, err
	}
	if wErr := pc.up.waitN(pc.ctx, n); wErr != nil {
		return n, addr, wErr
	}
	return n, addr, nil
}

// WriteTo 限制出向流量，仅当底层支持 NetPacketWriter 时可用
func (pc *ratePacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	npw, ok := pc.PacketConn.(N.NetPacketWriter)
	if !ok {
		return 0, net.ErrWriteToConnected
	}
	if pc.down != nil && len(p) > 0 {
		if err := pc.down.waitN(pc.ctx, len(p)); err != nil {
			return 0, err
		}
	}
	n, err := npw.WriteTo(p, addr)
	if err != nil && pc.down != nil {
		if rem := len(p) - n; rem > 0 {
			pc.down.refund(rem)
		}
	}
	return n, err
}
