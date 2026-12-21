# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.263'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.263/aviary_v1.0.263_darwin_arm64.tar.gz'
      sha256 '280d763f291c95340e8b0fa9805f2857bf93edc6daced34c974a078e125b298a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.263/aviary_v1.0.263_darwin_amd64.tar.gz'
      sha256 '3819f1bbb11b951c352455e248360bee417b1d7b3b3556325c0e5b1ab28841f3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.263/aviary_v1.0.263_linux_arm64.tar.gz'
      sha256 'eedb8c3d037ca5cb324194dae411f6cffa1926d17956c1bb43edfb2749782648'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.263/aviary_v1.0.263_linux_amd64.tar.gz'
      sha256 '1eb2075dbb8f5e438661a555db29cc857bce1ea3b34560d9711fef1936d447f2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
