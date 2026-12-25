# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.302'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.302/aviary_v1.0.302_darwin_arm64.tar.gz'
      sha256 '29d53c2c57ac8438c4283d783ad958bbaeffbb4273e6da2fef4429ab37f288eb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.302/aviary_v1.0.302_darwin_amd64.tar.gz'
      sha256 '882dabdc3d8e34f73f4ff556dae0e86582aab83101fb26ba8a6ccc883d553f02'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.302/aviary_v1.0.302_linux_arm64.tar.gz'
      sha256 'b312eb507c7577a68b369d327093321fd270ebb8e744fc50bc4ea989d3f55967'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.302/aviary_v1.0.302_linux_amd64.tar.gz'
      sha256 'ea5d886df4cfd119d4bf40fe94b34e24c79b26ae6098cd8e52145a5307874304'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
