# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.72'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.72/aviary_v1.0.72_darwin_arm64.tar.gz'
      sha256 'b407441f3152125ce0468b20c7ff5f607c4b5c6969f7480cdbecd3e865412578'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.72/aviary_v1.0.72_darwin_amd64.tar.gz'
      sha256 '764396ef2ad7d29b63ae5516110c032ab5d680f3bde17acfe23900f55e16df6d'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.72/aviary_v1.0.72_linux_arm64.tar.gz'
      sha256 'd3d4d3093e636b4dff6b083a93ff3cf47dce3210ab3b8417936f5565f2ef98a3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.72/aviary_v1.0.72_linux_amd64.tar.gz'
      sha256 'd008410537351f84fcedb86f5e0691a80d7d574e9d0d6550521035dc88e4c812'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
