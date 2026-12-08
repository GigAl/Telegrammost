"""Generate AMD64 COFF icon resources without imaging/network dependencies."""
import struct,sys
from pathlib import Path
# A standard COFF .rsrc section with RT_ICON and RT_GROUP_ICON resources.
ico=Path(sys.argv[1]).read_bytes()
count=struct.unpack_from('<H',ico,4)[0]
resources={3:{},14:{}}
group=bytearray(struct.pack('<HHH',0,1,count))
for i in range(count):
    entry=ico[6+i*16:22+i*16]
    length,offset=struct.unpack_from('<II',entry,8)
    resources[3][i+1]=ico[offset:offset+length]
    group+=entry[:12]+struct.pack('<H',i+1)
resources[14][1]=bytes(group)
data=bytearray()
leaves=[]
def directory(items):
    offset=len(data)
    data.extend(struct.pack('<IIHHHH',0,0,0,0,0,len(items))+bytes(8*len(items)))
    for i,(key,value) in enumerate(sorted(items.items())):
        if isinstance(value,dict): target=directory(value)|0x80000000
        else:
            target=len(data);data.extend(bytes(16));leaves.append((target,value))
        struct.pack_into('<II',data,offset+16+8*i,key,target)
    return offset
directory({kind:{ident:{1033:blob} for ident,blob in values.items()} for kind,values in resources.items()})
relocations=[]
for entry,blob in leaves:
    data.extend(bytes((-len(data))%4))
    struct.pack_into('<IIII',data,entry,len(data),len(blob),0,0)
    relocations.append(struct.pack('<IIH',entry,0,3)) # IMAGE_REL_AMD64_ADDR32NB
    data.extend(blob)
reloc=b''.join(relocations)
raw=60
symbol=raw+len(data)+len(reloc)
header=struct.pack('<HHIIIHH',0x8664,1,0,symbol,1,0,0)
section=struct.pack('<8sIIIIIIHHI',b'.rsrc\0\0\0',0,0,len(data),raw,raw+len(data),0,len(leaves),0,0x40000040)
sym=struct.pack('<8sIhHBB',b'.rsrc\0\0\0',0,1,0,3,0)
Path(sys.argv[2]).write_bytes(header+section+data+reloc+sym+struct.pack('<I',4))
