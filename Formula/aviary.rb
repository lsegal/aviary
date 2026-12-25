# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.297'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.297/aviary_v1.0.297_darwin_arm64.tar.gz'
      sha256 '6f51964c835bd7f76e7a5d08d264c0a8e677715589fbc3b31f60b5efa8b9b462'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.297/aviary_v1.0.297_darwin_amd64.tar.gz'
      sha256 '244e4bf6a1f0e95f61d638dde48a809c5511466b6aaf7f4174c259cde74d77b5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.297/aviary_v1.0.297_linux_arm64.tar.gz'
      sha256 'e288d70966ae1100ed072b1a8bd771ffeae3a53eecfadb00bcd3123f295fa156'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.297/aviary_v1.0.297_linux_amd64.tar.gz'
      sha256 '36696920eb737b2155325a6e8a8e3354cf03654995fc526ea4b84de85c35d394'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
