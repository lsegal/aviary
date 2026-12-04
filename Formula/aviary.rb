# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.81'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.81/aviary_v1.0.81_darwin_arm64.tar.gz'
      sha256 '53e3c712434f41ed1cf64d3de614bc025ec017d4ef8401037d235592a72e3f4b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.81/aviary_v1.0.81_darwin_amd64.tar.gz'
      sha256 '250f569e357db2bad3ee1039ee63deabaca5d7a167b8510494553d3f1220178e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.81/aviary_v1.0.81_linux_arm64.tar.gz'
      sha256 '924f8f42f0ec1dbd4ff675cd561a389cb5ff8bf9b856d27a89dc17e4818920b6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.81/aviary_v1.0.81_linux_amd64.tar.gz'
      sha256 '3dfce4f39dfade14e840bac59ab50c047d8a2515d1f1d02f70572c88abdceca6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
