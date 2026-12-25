# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.301'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.301/aviary_v1.0.301_darwin_arm64.tar.gz'
      sha256 'ff7c1c3337fbe72014e126f11e29af0cfa9c674509124a3e4a903f902f9d8e62'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.301/aviary_v1.0.301_darwin_amd64.tar.gz'
      sha256 'a1b6784c106252ca5aa495ee6fd574cb0fda6ca14b0b0ec76766c4c21e8e8ce6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.301/aviary_v1.0.301_linux_arm64.tar.gz'
      sha256 'b5415052029241f9339720431a419b594d0497f43c2bd102c1b12c2c66e64723'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.301/aviary_v1.0.301_linux_amd64.tar.gz'
      sha256 'b48290b81881b0d3144a8aaf323f63f3b9a4c8dab1a849ee062c4ec931fa0199'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
