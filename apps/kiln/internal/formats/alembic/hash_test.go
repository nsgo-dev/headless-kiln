package alembic

import "testing"

// hashVectors come from Alembic's own lib/Alembic/Util/{Murmur3,SpookyV2}.cpp built with clang on arm64: for data[i] = i*37+11 of each length, Murmur3, a one-shot Spooky hash, the same hash in two updates, that hash updated again after Final with the first min(len/2+5, len) bytes, and ShortEnd of the Spooky and Murmur3 words.
var hashVectors = [][11]uint64{
	{0, 0x0000000000000000, 0x0000000000000000, 0x232706fc6bf50919, 0x8b72ee65b4e851c7, 0x232706fc6bf50919, 0x8b72ee65b4e851c7, 0x232706fc6bf50919, 0x8b72ee65b4e851c7, 0x4b928a6312b27cf9, 0xe8845db5b0be6e82},
	{1, 0x932fc7cce617f1e7, 0x7a434b816c4508dc, 0xfdf03f88bcf5da72, 0x440345678a9ae96a, 0xfdf03f88bcf5da72, 0x440345678a9ae96a, 0x35ecb23cbd5e79d3, 0x6bce984e8ac97d65, 0xcb91effd9fcb50a0, 0x8cc62615f41f3699},
	{7, 0x8340cc686662983b, 0xa08f38dfaa7ff6f9, 0xc9d3e5dd359009d7, 0x9696d9e8bdfa7e8c, 0xc9d3e5dd359009d7, 0x9696d9e8bdfa7e8c, 0x538876205ed34b99, 0x36753d3a7d6b7d70, 0xfa528ea224e4a687, 0x7f6d17c037c41b23},
	{12, 0x11eea59fafc3bbb8, 0xde304d589b0ddbf8, 0x31a8b16c94787304, 0x957ada3724f09804, 0x31a8b16c94787304, 0x957ada3724f09804, 0xc7fb39b891273cad, 0x65db11f87f1e8efb, 0xe37ceab0eba407ee, 0xeae2079480c17552},
	{15, 0x2906f047b67f83ff, 0x49ca338fe7701fac, 0x0b27cadce7911a15, 0xafd8fa488ce98414, 0x0b27cadce7911a15, 0xafd8fa488ce98414, 0x3268b86153ceab47, 0x6fda41d74b55c494, 0x096dfefc4c87f0fb, 0xd65492cdc831abf4},
	{16, 0xda9c66580c5ef0fb, 0x885aae87bb6c5ff7, 0xc224f1abd986f0e9, 0x71d2f73a620c8555, 0xc224f1abd986f0e9, 0x71d2f73a620c8555, 0x6062d04b47695d06, 0x07f6152d0b843970, 0xb3c965d4b97b93c4, 0x8786c014d2f1340c},
	{31, 0xb1ca061ed4c5532f, 0xcb6926489e7b3763, 0x1627d7f01b2dd9d7, 0x11bd371ac45ecea7, 0x1627d7f01b2dd9d7, 0x11bd371ac45ecea7, 0xbb4f1bb7f922313c, 0x5a297d07df02db95, 0xe8082f6c9b9cd21f, 0xb6dfb796b943f001},
	{32, 0xaf7374eb8efe799b, 0x3a5200924dcdd6ff, 0xe1fb2ff02aeaf41e, 0xa39ed57ac2033d06, 0xe1fb2ff02aeaf41e, 0xa39ed57ac2033d06, 0x521b0e29324b97e7, 0x379110f572635583, 0xbc554e0131482ab5, 0x0da397294f66069d},
	{33, 0x08b88a88c3099ba9, 0x15c06fbdb5df8af9, 0x983ec3a3cb0b2984, 0x4a1fbed45b35206b, 0x983ec3a3cb0b2984, 0x4a1fbed45b35206b, 0xe70cb6a69407573b, 0xe407ce4242b76783, 0x484c6258518e4cf5, 0x9c220de9d81a1f40},
	{95, 0x32d92694320766ed, 0xbb8e8fec55cdb4c6, 0xcbf10e2aa2dac919, 0x08e34086e8a2ab5c, 0xcbf10e2aa2dac919, 0x08e34086e8a2ab5c, 0xaff8091c12f87a50, 0x37717b6072f87fe5, 0x5b835f67fc14c42a, 0x3c425ea16924e238},
	{96, 0xa0e81018ddeb9b7e, 0x45a4fa7b2517d914, 0xb406ada71ee586c4, 0x62fd2d6b3a58be55, 0xb406ada71ee586c4, 0x62fd2d6b3a58be55, 0x4e7ec6e1ed81d625, 0x69ca78827f8ba876, 0x3cf304ad3dd2114a, 0xb2fc1c4c18a5d38f},
	{191, 0x479fd6c70f797211, 0xed8fd4d533e72932, 0x2a6d3a575ee1082a, 0x573fd58912f9b7f5, 0x2a6d3a575ee1082a, 0x573fd58912f9b7f5, 0x7e551d2bd1bf9fc1, 0x4edfe513739d0f3f, 0xdf8415dc2828eb48, 0xd5924d68e02834bd},
	{192, 0x2a992c8f478e409c, 0x20d85df214768bb9, 0x0907e64f76e462fd, 0xda62f18036cba74b, 0x0907e64f76e462fd, 0xda62f18036cba74b, 0x65cc558fe3c14439, 0x78b65d9da279ff6e, 0xa2bf4dcf68e4dffa, 0x3b388ad000d842a6},
	{193, 0x316c08105d6e0674, 0x8ec62a0a869b7559, 0x69f2af757102e549, 0x8d499e7a7dcd5479, 0x69f2af757102e549, 0x8d499e7a7dcd5479, 0xbf532cdbb43c6767, 0x337aee53cadc5284, 0x46b7cef6f129034d, 0x5cde68a467727493},
	{300, 0xb7919b5d36b56159, 0x937f7b2c89fc4737, 0x0f79a765f2bb6b15, 0x2f751c17f64ad611, 0x0f79a765f2bb6b15, 0x2f751c17f64ad611, 0x4f712c16ed86595a, 0xc17569020411778f, 0xc4db32005052d002, 0x360d12e289bc99b6},
	{500, 0x4a7ba1d6d8e51d82, 0xd927c5afe753fd4d, 0xe41f9a12beb9223b, 0x8aa0e15dec9fbf0c, 0xe41f9a12beb9223b, 0x8aa0e15dec9fbf0c, 0x179524ef60d40a9a, 0x2faaba75f56e2eeb, 0x19f70af76cca329e, 0xe70490cc1e096aaf},
}

func TestHashesMatchAlembic(t *testing.T) {
	for _, v := range hashVectors {
		n := int(v[0])
		d := make([]byte, n)
		for i := range d {
			d[i] = byte(i*37 + 11)
		}
		if m := murmur3(d); m != [2]uint64{v[1], v[2]} {
			t.Errorf("len %d: murmur3 %x, want %x %x", n, m, v[1], v[2])
		}
		s := newSpooky()
		s.update(d)
		if a, b := s.final(); a != v[3] || b != v[4] {
			t.Errorf("len %d: spooky %x %x, want %x %x", n, a, b, v[3], v[4])
		}
		s2 := newSpooky()
		s2.update(d[:n/3])
		s2.update(d[n/3:])
		if a, b := s2.final(); a != v[5] || b != v[6] {
			t.Errorf("len %d: chunked spooky %x %x, want %x %x", n, a, b, v[5], v[6])
		}
		s2.update(d[:min(n/2+5, n)])
		if a, b := s2.final(); a != v[7] || b != v[8] {
			t.Errorf("len %d: spooky updated after final %x %x, want %x %x", n, a, b, v[7], v[8])
		}
		if a, b, _, _ := spookyShortEnd(v[3], v[4], v[1], v[2]); a != v[9] || b != v[10] {
			t.Errorf("len %d: ShortEnd %x %x, want %x %x", n, a, b, v[9], v[10])
		}
	}
}
