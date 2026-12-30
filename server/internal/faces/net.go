package faces

import (
	_ "embed"
	"encoding/binary"
	"math"
	"sync"
)

// yunet.onnx is YuNet (Wu, Peng, Yu: "YuNet: A Tiny Millisecond-level Face
// Detector", 2023), a network of 53,000 numbers that finds faces from any side
// and at any lean, the file as OpenCV publishes it. See LICENSE-yunet.
//
//go:embed yunet.onnx
var yunet []byte

// layer is a convolution: the weights of each plane that it draws, and what it
// adds to all of that plane.
type layer struct{ weights, plus []float32 }

// layers are the network's, in the order they are run. The file is a protobuf
// message: in its graph (7) are nodes (1), which name their inputs (1), and
// tensors (5) with a name (8) and numbers (9).
var layers = sync.OnceValue(func() (all []layer) {
	numbers, steps := map[string][]float32{}, [][]string{}
	fields(yunet, 7, func(graph []byte) {
		fields(graph, 5, func(tensor []byte) {
			var list []float32
			fields(tensor, 9, func(raw []byte) {
				for ; len(raw) >= 4; raw = raw[4:] {
					list = append(list, math.Float32frombits(binary.LittleEndian.Uint32(raw)))
				}
			})
			fields(tensor, 8, func(name []byte) { numbers[string(name)] = list })
		})
		fields(graph, 1, func(node []byte) {
			var inputs []string
			fields(node, 1, func(name []byte) { inputs = append(inputs, string(name)) })
			steps = append(steps, inputs)
		})
	})
	for _, in := range steps {
		if len(in) == 3 && len(numbers[in[1]]) > 0 { // what it is drawn from, weights, plus
			all = append(all, layer{numbers[in[1]], numbers[in[2]]})
		}
	}
	return all
})

// fields calls do with every field of this number in a protobuf message that
// holds bytes.
func fields(message []byte, number uint64, do func([]byte)) {
	for len(message) > 0 {
		key, n := binary.Uvarint(message)
		message = message[n:]
		switch key & 7 {
		case 0:
			_, n = binary.Uvarint(message)
			message = message[n:]
		case 2:
			size, n := binary.Uvarint(message)
			if key>>3 == number {
				do(message[n : n+int(size)])
			}
			message = message[n+int(size):]
		case 5:
			message = message[4:]
		default:
			message = message[8:]
		}
	}
}

// planes are what one layer hands to the next.
type planes struct {
	width, height int
	of            [][]float32
}

// network runs on pictures of one size; it is used by one goroutine at a time.
type network struct {
	layers []layer
	next   int       // of them
	room   []float32 // for all planes of a picture, used again for the next one
	used   int
	edged  []float32 // one plane with a point of nothing on every side
}

func (n *network) planes(count, width, height int) planes {
	p := planes{width, height, make([][]float32, count)}
	for i := range p.of {
		if n.used+width*height > len(n.room) {
			n.room, n.used = make([]float32, max(2*len(n.room), 64*width*height)), 0
		}
		p.of[i] = n.room[n.used:][: width*height : width*height]
		n.used += width * height
	}
	return p
}

// run is what the network answers for a picture whose sides are multiples of 32,
// its green, blue and red one after the other: for every 8th, 16th and 32nd point
// across and down, in 1 plane whether it is a face, in 4 its box, in 1 whether
// there is a thing, in 10 its points.
func (n *network) run(picture []byte, width, height int) (answers [4][3]planes) {
	n.layers, n.next, n.used = layers(), 1, 0
	if size := (width/2 + 2) * (height/2 + 2); len(n.edged) < size {
		n.edged = make([]float32, size)
	}
	x := half(n, n.unit(n.begin(picture, width, height), true))
	x = half(n, n.units(n.units(x)))
	eighth := n.units(x)
	sixteenth := n.units(half(n, eighth))
	far := n.unit(n.units(half(n, sixteenth)), true)
	middle := n.unit(onto(sixteenth, far), true)
	near := n.unit(onto(eighth, middle), true)
	for what := range answers {
		for i, from := range []planes{near, middle, far} {
			answers[what][i] = n.unit(from, false)
		}
	}
	return answers
}

// begin draws 16 planes of half the size, each point from the 3 × 3 about it in
// all three colours. The network has blue first.
func (n *network) begin(picture []byte, width, height int) planes {
	out, edged, wide := n.planes(16, width/2, height/2), make([]float32, 3*(width+1)*(height+1)), width+1
	for c, from := range []int{1, 0, 2} { // each with a line of nothing above and before it
		for y := range height {
			to := edged[(c*(height+1)+y+1)*wide+1:][:width]
			for x, v := range picture[(from*height+y)*width:][:width] {
				to[x] = float32(v)
			}
		}
	}
	for i, plane := range out.of {
		for at := range plane {
			plane[at] = n.layers[0].plus[i]
		}
		for c := range 3 {
			k := n.layers[0].weights[27*i+9*c:][:9]
			for y := range out.height {
				from, to := edged[(c*(height+1)+2*y)*wide:], plane[y*out.width:][:out.width]
				a, b, d := from[:wide], from[wide:][:wide], from[2*wide:][:wide]
				for x := range to {
					to[x] += (k[0]*a[2*x] + k[1]*a[2*x+1] + k[2]*a[2*x+2]) + (k[3]*b[2*x] + k[4]*b[2*x+1] + k[5]*b[2*x+2]) + (k[6]*d[2*x] + k[7]*d[2*x+1] + k[8]*d[2*x+2])
				}
			}
		}
		for at, v := range plane {
			plane[at] = max(v, 0)
		}
	}
	return out
}

func (n *network) units(in planes) planes { return n.unit(n.unit(in, true), true) }

// unit is what the network is built of, two layers: each new plane is mixed from
// all that there are, point by point, and then from the 3 × 3 about each point.
// cut: nothing below 0 is handed on.
func (n *network) unit(in planes, cut bool) planes {
	mix, about := n.layers[n.next], n.layers[n.next+1]
	n.next += 2
	out, w, wide := n.planes(len(mix.plus), in.width, in.height), in.width, in.width+2
	edged := n.edged[:wide*(in.height+2)]
	clear(edged[:wide])
	clear(edged[wide*(in.height+1):])
	for i, plane := range out.of {
		weights := mix.weights[i*len(in.of):][:len(in.of)]
		for y := range in.height {
			row := edged[(y+1)*wide+1:][:w]
			for x := range row {
				row[x] = mix.plus[i]
			}
			edged[(y+1)*wide], edged[(y+2)*wide-1] = 0, 0
			for j := 0; j < len(in.of); j += 8 {
				mix8(row, in.of[j:j+8], y*w, weights[j:j+8])
			}
		}
		k, plus := about.weights[9*i:][:9], about.plus[i]
		k0, k1, k2, k3, k4, k5, k6, k7, k8 := k[0], k[1], k[2], k[3], k[4], k[5], k[6], k[7], k[8]
		for y := range in.height {
			row, above := plane[y*w:][:w], edged[y*wide:]
			a, b, c := above[:w], above[1:][:w], above[2:][:w]
			d, e, f := above[wide:][:w], above[wide+1:][:w], above[wide+2:][:w]
			g, h, j := above[2*wide:][:w], above[2*wide+1:][:w], above[2*wide+2:][:w]
			for x := range row {
				v := plus + (k0*a[x] + k1*b[x] + k2*c[x]) + (k3*d[x] + k4*e[x] + k5*f[x]) + (k6*g[x] + k7*h[x] + k8*j[x])
				if cut && v < 0 {
					v = 0
				}
				row[x] = v
			}
		}
	}
	return out
}

// mix8 adds a row of eight planes, each as much as it weighs.
func mix8(row []float32, from [][]float32, at int, w []float32) {
	a, b, c, d := from[0][at:][:len(row)], from[1][at:][:len(row)], from[2][at:][:len(row)], from[3][at:][:len(row)]
	e, f, g, h := from[4][at:][:len(row)], from[5][at:][:len(row)], from[6][at:][:len(row)], from[7][at:][:len(row)]
	w0, w1, w2, w3, w4, w5, w6, w7 := w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7]
	for x := range row {
		row[x] += (w0*a[x] + w1*b[x]) + (w2*c[x] + w3*d[x]) + ((w4*e[x] + w5*f[x]) + (w6*g[x] + w7*h[x]))
	}
}

// half keeps the largest of every 2 × 2 points.
func half(n *network, in planes) planes {
	out := n.planes(len(in.of), in.width/2, in.height/2)
	for i, from := range in.of {
		for y := range out.height {
			a, b := from[2*y*in.width:][:in.width], from[(2*y+1)*in.width:][:in.width]
			for x := range out.width {
				out.of[i][y*out.width+x] = max(a[2*x], a[2*x+1], b[2*x], b[2*x+1])
			}
		}
	}
	return out
}

// onto adds planes of half the size to larger ones.
func onto(large, small planes) planes {
	for i, plane := range large.of {
		for at := range plane {
			plane[at] += small.of[i][at/large.width/2*small.width+at%large.width/2]
		}
	}
	return large
}
