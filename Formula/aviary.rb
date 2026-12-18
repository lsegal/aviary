# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.212'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.212/aviary_v1.0.212_darwin_arm64.tar.gz'
      sha256 '0b36faeae649d801c97f5a494cf20bc8d9f4fca48456418aacf28ce181e36978'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.212/aviary_v1.0.212_darwin_amd64.tar.gz'
      sha256 '9d6a3137e41d7c101f59120a91cd2b95634658c9405b2cb80251e3f18ba1eb50'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.212/aviary_v1.0.212_linux_arm64.tar.gz'
      sha256 'bc7b1b3908dfc4d4e802716d3fea35c6e7c4ea51c73dc97cab90864ec913bf99'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.212/aviary_v1.0.212_linux_amd64.tar.gz'
      sha256 'b2b2713391f9bce6e73d3f2789f2846404cc4a1abeeeed34c309beb94a3d2504'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
