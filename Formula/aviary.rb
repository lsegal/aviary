# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.53'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.53/aviary_v1.0.53_darwin_arm64.tar.gz'
      sha256 '240e952d458a6cf2e429c4ab9318984f347cf4b16bb4ea9e61c1301a0a2b2b97'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.53/aviary_v1.0.53_darwin_amd64.tar.gz'
      sha256 '442b89d3c507add756ed293530782ced73047ec51b739752d4a883f3fa68c629'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.53/aviary_v1.0.53_linux_arm64.tar.gz'
      sha256 '7db0c0ffbcb0628524167c4d38dd927d3635e800483d4a0adf1e7060a5277c3e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.53/aviary_v1.0.53_linux_amd64.tar.gz'
      sha256 'c9d6697cd0486409eb4dc47df94e4e2c797376cc2a6d169749fc2b318ab2e8fc'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
