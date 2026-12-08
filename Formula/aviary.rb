# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.118'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.118/aviary_v1.0.118_darwin_arm64.tar.gz'
      sha256 '41832283aa77604762838084554e63d5657756336b8946117005fdb2bb7f61c1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.118/aviary_v1.0.118_darwin_amd64.tar.gz'
      sha256 '8d2b0bdb0d83ccccdf555e59558858e75d8f28d2e336c03191302166dbdfa741'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.118/aviary_v1.0.118_linux_arm64.tar.gz'
      sha256 '978a2190da29f5dc66d25c48312413c74576604cc506dfe1374b5478a1959bf7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.118/aviary_v1.0.118_linux_amd64.tar.gz'
      sha256 'e380a1f98898a4f88ef5d98260fb7c2c4db3fcb675c299c3831e319df67317f8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
