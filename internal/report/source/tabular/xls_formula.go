package tabular

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/shakinm/xlsReader/cfb"
)

// xlsReader omits FORMULA records. Restore cached numeric results from the
// workbook stream without executing a formula, macro, or external link.
func xlsCachedNumbers(path string, sheets int) ([]map[[2]int]string, error) {
	compound, err := cfb.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer compound.CloseFile()
	var book, root *cfb.Directory
	for _, entry := range compound.GetDirs() {
		switch entry.Name() {
		case "Workbook", "Book":
			book = entry
		case "Root Entry":
			root = entry
		}
	}
	if book == nil || root == nil {
		return nil, fmt.Errorf("xls: 未找到工作簿数据流")
	}
	size := binary.LittleEndian.Uint32(book.StreamSize[:])
	if size > 64<<20 {
		return nil, fmt.Errorf("xls: 工作簿数据流超过安全上限")
	}
	reader, err := compound.OpenObject(book, root)
	if err != nil {
		return nil, err
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	var offsets []int
	err = walkBIFFRecords(data, 0, func(kind uint16, payload []byte) {
		if kind == 0x0085 && len(payload) >= 4 {
			offsets = append(offsets, int(binary.LittleEndian.Uint32(payload)))
		}
	})
	if err != nil {
		return nil, err
	}
	if len(offsets) != sheets {
		return nil, fmt.Errorf("xls: 工作表目录与数据流不一致")
	}
	values := make([]map[[2]int]string, sheets)
	for i, offset := range offsets {
		cells := make(map[[2]int]string)
		err := walkBIFFRecords(data, offset, func(kind uint16, payload []byte) {
			if kind != 0x0006 || len(payload) < 14 || binary.LittleEndian.Uint16(payload[12:14]) == 0xffff {
				return
			}
			value := math.Float64frombits(binary.LittleEndian.Uint64(payload[6:14]))
			row, col := int(binary.LittleEndian.Uint16(payload)), int(binary.LittleEndian.Uint16(payload[2:]))
			if col < 256 && !math.IsNaN(value) && !math.IsInf(value, 0) {
				cells[[2]int{row, col}] = strconv.FormatFloat(value, 'f', -1, 64)
			}
		})
		if err != nil {
			return nil, err
		}
		values[i] = cells
	}
	return values, nil
}

func walkBIFFRecords(data []byte, start int, visit func(uint16, []byte)) error {
	if start < 0 || start > len(data)-4 {
		return fmt.Errorf("xls: 数据流偏移无效")
	}
	for off := start; off+4 <= len(data); {
		kind := binary.LittleEndian.Uint16(data[off:])
		n := int(binary.LittleEndian.Uint16(data[off+2:]))
		off += 4
		if n > len(data)-off {
			return fmt.Errorf("xls: 数据流记录不完整")
		}
		if kind == 0x000a {
			return nil
		}
		visit(kind, data[off:off+n])
		off += n
	}
	return fmt.Errorf("xls: 数据流缺少结束记录")
}
