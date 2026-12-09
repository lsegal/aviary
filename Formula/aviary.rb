# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.139'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.139/aviary_v1.0.139_darwin_arm64.tar.gz'
      sha256 '308064efa1008ab47a4aade345589e9d79418188fd1e8a50e7f4951ccca98e74'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.139/aviary_v1.0.139_darwin_amd64.tar.gz'
      sha256 'f833a17857ad597f62731ba3b374729f1e173fa8191652e7398349fe12c300d8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.139/aviary_v1.0.139_linux_arm64.tar.gz'
      sha256 '81afa7447d39ea96221591364fe7bb6891330fe30865a4741a1e5a4535d63c30'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.139/aviary_v1.0.139_linux_amd64.tar.gz'
      sha256 '1707ee2d26b28acb53cfbdc8391816abfd17bfdf6f7c5b7ba86a865197bdfd1e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
